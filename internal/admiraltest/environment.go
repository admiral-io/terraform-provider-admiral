package admiraltest

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	environmentv1 "go.admiral.io/sdk/proto/admiral/api/environment/v1"
)

type environmentAPI struct {
	environmentv1.UnimplementedEnvironmentAPIServer

	s *Server
}

// environment resolves projects/{project}/environments/{environment}, each
// segment by name or uid. The project may be `-` only beside an environment
// uid.
func (s *Server) environment(resourceName string) *environmentv1.Environment {
	parts := strings.Split(resourceName, "/")
	if len(parts) != 4 {
		return nil
	}

	projectSeg, envSeg := parts[1], parts[3]

	if e, ok := s.envs[envSeg]; ok {
		if projectSeg == "-" {
			return e
		}

		if p := s.projectBySegment(projectSeg); p != nil && p.GetUid() == e.GetProjectId() {
			return e
		}

		return nil
	}

	if projectSeg == "-" {
		return nil
	}

	p := s.projectBySegment(projectSeg)
	if p == nil {
		return nil
	}

	for _, e := range s.envs {
		if e.GetProjectId() == p.GetUid() && e.GetName() == envSeg {
			return e
		}
	}

	return nil
}

func (a *environmentAPI) CreateEnvironment(_ context.Context, req *environmentv1.CreateEnvironmentRequest) (*environmentv1.CreateEnvironmentResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	if prior, ok := replay[*environmentv1.CreateEnvironmentResponse](s, req.GetRequestId()); ok {
		return prior, nil
	}

	p := s.projectBySegment(strings.TrimPrefix(req.GetParent(), "projects/"))
	if p == nil {
		return nil, status.Error(codes.NotFound, "project not found")
	}

	if s.environment(p.GetResourceName()+"/environments/"+req.GetEnvironment().GetName()) != nil {
		return nil, status.Error(codes.AlreadyExists, "the project already has an environment with that name")
	}

	e := proto.CloneOf(req.GetEnvironment())
	e.Uid = NewUID("env")
	e.ProjectId = p.GetUid()
	e.ResourceName = p.GetResourceName() + "/environments/" + e.GetName()
	e.CreatedAt = timestamppb.Now()
	s.touch(&e.Etag, &e.UpdatedAt)
	s.envs[e.Uid] = e

	resp := &environmentv1.CreateEnvironmentResponse{Environment: proto.CloneOf(e)}
	s.remember(req.GetRequestId(), resp)

	return resp, nil
}

func (a *environmentAPI) GetEnvironment(_ context.Context, req *environmentv1.GetEnvironmentRequest) (*environmentv1.GetEnvironmentResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	e := s.environment(req.GetResourceName())
	if e == nil {
		return nil, status.Error(codes.NotFound, "environment not found")
	}

	return &environmentv1.GetEnvironmentResponse{Environment: proto.CloneOf(e)}, nil
}

func (a *environmentAPI) UpdateEnvironment(_ context.Context, req *environmentv1.UpdateEnvironmentRequest) (*environmentv1.UpdateEnvironmentResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	in := req.GetEnvironment()

	e := s.environment(in.GetResourceName())
	if e == nil {
		return nil, status.Error(codes.NotFound, "environment not found")
	}

	if err := checkEtag(in.GetEtag(), e.GetEtag()); err != nil {
		return nil, err
	}

	if in.GetName() != "" && in.GetName() != e.GetName() {
		return nil, status.Error(codes.InvalidArgument, "name is immutable; rename the environment with RenameEnvironment")
	}

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "display_name":
			e.DisplayName = in.DisplayName
		case "description":
			e.Description = in.GetDescription()
		case "labels":
			e.Labels = in.GetLabels()
		case "agents", "approval", "infra_backend", "infra_engine", "tracking":
			return nil, status.Errorf(codes.Unimplemented, "admiraltest does not keep %q", path)
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask names %q, which can't be updated", path)
		}
	}

	s.touch(&e.Etag, &e.UpdatedAt)

	return &environmentv1.UpdateEnvironmentResponse{Environment: proto.CloneOf(e)}, nil
}

func (a *environmentAPI) RenameEnvironment(_ context.Context, req *environmentv1.RenameEnvironmentRequest) (*environmentv1.RenameEnvironmentResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	e := s.environment(req.GetResourceName())
	if e == nil {
		return nil, status.Error(codes.NotFound, "environment not found")
	}

	if err := checkEtag(req.GetEtag(), e.GetEtag()); err != nil {
		return nil, err
	}

	project := e.GetResourceName()[:strings.Index(e.GetResourceName(), "/environments/")]
	if other := s.environment(project + "/environments/" + req.GetNewName()); other != nil && other != e {
		return nil, status.Error(codes.AlreadyExists, "another environment in the project has that name")
	}

	e.Name = req.GetNewName()
	e.ResourceName = project + "/environments/" + e.GetName()
	s.touch(&e.Etag, &e.UpdatedAt)

	return &environmentv1.RenameEnvironmentResponse{Environment: proto.CloneOf(e)}, nil
}

func (a *environmentAPI) DeleteEnvironment(_ context.Context, req *environmentv1.DeleteEnvironmentRequest) (*environmentv1.DeleteEnvironmentResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	e := s.environment(req.GetResourceName())
	if e == nil {
		return nil, status.Error(codes.NotFound, "environment not found")
	}

	if err := checkEtag(req.GetEtag(), e.GetEtag()); err != nil {
		return nil, err
	}

	delete(s.envs, e.GetUid())

	return &environmentv1.DeleteEnvironmentResponse{}, nil
}
