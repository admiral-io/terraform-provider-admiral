// Package admiraltest serves an in-memory Admiral API for the provider's
// tests. It keeps projects and environments, and answers them the way the
// proto comments say admiral-api does: a resource is addressed by its name or
// its uid, a rename keeps the uid and frees the old name, every change moves
// the etag, and a request the proto's validation rules refuse is refused
// with InvalidArgument before the fake looks at it.
package admiraltest

import (
	"context"
	"crypto/rand"
	"fmt"
	"hash/crc32"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"

	"buf.build/go/protovalidate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	environmentv1 "go.admiral.io/sdk/proto/admiral/api/environment/v1"
	projectv1 "go.admiral.io/sdk/proto/admiral/api/project/v1"
)

// Server is a running fake. Its fields record what the provider sent.
type Server struct {
	// Addr is the host:port the fake listens on, in plaintext.
	Addr string

	mu       sync.Mutex
	projects map[string]*projectv1.Project
	envs     map[string]*environmentv1.Environment
	requests map[string]proto.Message
	calls    []Call
	serial   int
}

// Call is one RPC the fake answered: its method name, such as
// "RenameProject", and the request.
type Call struct {
	Method  string
	Request proto.Message
}

// Start serves a fake on a loopback port until the test ends.
func Start(t *testing.T) *Server {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("admiraltest: listen: %v", err)
	}

	validator, err := protovalidate.New()
	if err != nil {
		t.Fatalf("admiraltest: validator: %v", err)
	}

	s := &Server{
		Addr:     lis.Addr().String(),
		projects: map[string]*projectv1.Project{},
		envs:     map[string]*environmentv1.Environment{},
		requests: map[string]proto.Message{},
	}

	gs := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		msg, ok := req.(proto.Message)
		if ok {
			s.record(info.FullMethod, msg)

			if err := validator.Validate(msg); err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
		}

		return handler(ctx, req)
	}))
	projectv1.RegisterProjectAPIServer(gs, &projectAPI{s: s})
	environmentv1.RegisterEnvironmentAPIServer(gs, &environmentAPI{s: s})

	go func() { _ = gs.Serve(lis) }()

	t.Cleanup(gs.Stop)

	return s
}

// Requests returns the requests the fake answered for one method, such as
// "RenameProject", in order.
func Requests[T proto.Message](s *Server, method string) []T {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []T

	for _, c := range s.calls {
		if req, ok := c.Request.(T); ok && c.Method == method {
			out = append(out, req)
		}
	}

	return out
}

// Project returns a copy of the project with the given uid, or nil.
func (s *Server) Project(uid string) *projectv1.Project {
	s.mu.Lock()
	defer s.mu.Unlock()

	if p, ok := s.projects[uid]; ok {
		return proto.CloneOf(p)
	}

	return nil
}

// UpdateProjectOutOfBand changes a project as another client would, moving
// its etag.
func (s *Server) UpdateProjectOutOfBand(uid string, change func(*projectv1.Project)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.projects[uid]
	change(p)
	s.touch(&p.Etag, &p.UpdatedAt)
}

func (s *Server) record(fullMethod string, msg proto.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, Call{Method: fullMethod[strings.LastIndex(fullMethod, "/")+1:], Request: proto.Clone(msg)})
}

func (s *Server) touch(etag *string, updated **timestamppb.Timestamp) {
	s.serial++
	*etag = fmt.Sprintf("W/\"%d\"", s.serial)
	*updated = timestamppb.Now()
}

// replay returns a copy of the first answer to a create's request_id. A
// create without one always creates.
func replay[T proto.Message](s *Server, requestID string) (T, bool) {
	var zero T

	if requestID == "" {
		return zero, false
	}

	resp, ok := s.requests[requestID].(T)
	if !ok {
		return zero, false
	}

	return proto.CloneOf(resp), true
}

func (s *Server) remember(requestID string, resp proto.Message) {
	if requestID != "" {
		s.requests[requestID] = resp
	}
}

func (s *Server) projectBySegment(seg string) *projectv1.Project {
	if p, ok := s.projects[seg]; ok {
		return p
	}

	for _, p := range s.projects {
		if p.GetResourceName() == "projects/"+seg {
			return p
		}
	}

	return nil
}

func checkEtag(sent, current string) error {
	if sent != "" && sent != current {
		return status.Error(codes.Aborted, "the resource changed since it was read")
	}

	return nil
}

// NewUID returns a uid with the given prefix, such as "prj", in the API's
// shape: the prefix, a hyphen and twelve base36 characters.
func NewUID(prefix string) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"

	b := make([]byte, 12)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}

		b[i] = alphabet[n.Int64()]
	}

	return prefix + "-" + string(b)
}

// APIKey returns a key the SDK's format check accepts. The fake does not
// check credentials.
func APIKey() string {
	const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

	body := "adms_" + strings.Repeat("a", 54-5-6)
	n := crc32.ChecksumIEEE([]byte(body))
	sum := make([]byte, 6)

	for i := 5; i >= 0; i-- {
		sum[i] = base62[n%62]
		n /= 62
	}

	return body + string(sum)
}
