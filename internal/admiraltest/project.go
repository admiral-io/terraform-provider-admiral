package admiraltest

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	projectv1 "go.admiral.io/sdk/proto/admiral/api/project/v1"
)

type projectAPI struct {
	projectv1.UnimplementedProjectAPIServer

	s *Server
}

func (a *projectAPI) CreateProject(_ context.Context, req *projectv1.CreateProjectRequest) (*projectv1.CreateProjectResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	if prior, ok := replay[*projectv1.CreateProjectResponse](s, req.GetRequestId()); ok {
		return prior, nil
	}

	if s.projectBySegment(req.GetProjectId()) != nil {
		return nil, status.Error(codes.AlreadyExists, "a project with that id already exists")
	}

	p := proto.CloneOf(req.GetProject())
	p.Uid = NewUID("prj")
	p.Name = "projects/" + req.GetProjectId()
	p.CreatedAt = timestamppb.Now()
	s.touch(&p.Etag, &p.UpdatedAt)
	s.projects[p.Uid] = p

	resp := &projectv1.CreateProjectResponse{Project: proto.CloneOf(p)}
	s.remember(req.GetRequestId(), resp)

	return resp, nil
}

func (a *projectAPI) GetProject(_ context.Context, req *projectv1.GetProjectRequest) (*projectv1.GetProjectResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.projectBySegment(strings.TrimPrefix(req.GetName(), "projects/"))
	if p == nil {
		return nil, status.Error(codes.NotFound, "project not found")
	}

	return &projectv1.GetProjectResponse{Project: proto.CloneOf(p)}, nil
}

func (a *projectAPI) UpdateProject(_ context.Context, req *projectv1.UpdateProjectRequest) (*projectv1.UpdateProjectResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	in := req.GetProject()

	p := s.projectBySegment(strings.TrimPrefix(in.GetName(), "projects/"))
	if p == nil {
		return nil, status.Error(codes.NotFound, "project not found")
	}

	if err := checkEtag(in.GetEtag(), p.GetEtag()); err != nil {
		return nil, err
	}

	for _, path := range req.GetUpdateMask().GetPaths() {
		switch path {
		case "display_name":
			p.DisplayName = in.DisplayName
		case "description":
			p.Description = in.GetDescription()
		case "labels":
			p.Labels = in.GetLabels()
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask names %q, which can't be updated", path)
		}
	}

	s.touch(&p.Etag, &p.UpdatedAt)

	return &projectv1.UpdateProjectResponse{Project: proto.CloneOf(p)}, nil
}

func (a *projectAPI) RenameProject(_ context.Context, req *projectv1.RenameProjectRequest) (*projectv1.RenameProjectResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.projectBySegment(strings.TrimPrefix(req.GetName(), "projects/"))
	if p == nil {
		return nil, status.Error(codes.NotFound, "project not found")
	}

	if err := checkEtag(req.GetEtag(), p.GetEtag()); err != nil {
		return nil, err
	}

	if other := s.projectBySegment(req.GetProjectId()); other != nil && other != p {
		return nil, status.Error(codes.AlreadyExists, "another project has that id")
	}

	oldName := p.GetName()
	p.Name = "projects/" + req.GetProjectId()
	s.touch(&p.Etag, &p.UpdatedAt)

	for _, e := range s.envs {
		if strings.HasPrefix(e.GetName(), oldName+"/") {
			e.Name = p.GetName() + strings.TrimPrefix(e.GetName(), oldName)
		}
	}

	return &projectv1.RenameProjectResponse{Project: proto.CloneOf(p)}, nil
}

func (a *projectAPI) DeleteProject(_ context.Context, req *projectv1.DeleteProjectRequest) (*projectv1.DeleteProjectResponse, error) {
	s := a.s
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.projectBySegment(strings.TrimPrefix(req.GetName(), "projects/"))
	if p == nil {
		return nil, status.Error(codes.NotFound, "project not found")
	}

	if err := checkEtag(req.GetEtag(), p.GetEtag()); err != nil {
		return nil, err
	}

	for _, e := range s.envs {
		if e.GetProjectId() == p.GetUid() {
			return nil, status.Error(codes.FailedPrecondition, "the project has environments")
		}
	}

	delete(s.projects, p.GetUid())

	return &projectv1.DeleteProjectResponse{}, nil
}
