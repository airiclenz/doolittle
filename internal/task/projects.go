package task

import (
	"context"
	"slices"
)

// AreaProjects is one open area with the open projects below it.
type AreaProjects struct {
	// Area is the area itself.
	Area Summary

	// Projects are the open projects anywhere below the area, in tree order;
	// nil when there are none.
	Projects []Summary
}

// ProjectMap is how the open projects of a space sit in its open areas.
type ProjectMap struct {
	// Areas are the open areas, each with its projects, in tree order; nil when
	// there are none.
	Areas []AreaProjects

	// Unfiled are the open projects below no area, the inbox's included, in
	// tree order; nil when there are none.
	Unfiled []Summary
}

// Projects returns the open areas of the space spaceID, each with the open
// projects anywhere below it, and the open projects below no area. An area is
// a standing task at the top of the tree other than the inbox; a project is a
// task carrying ProjectLabel. Closed tasks, a retired area among them, and the
// tasks below them are left out. It fails with ErrUnknownSpace for an unknown
// space.
func (s *Service) Projects(ctx context.Context, spaceID string) (ProjectMap, error) {
	nodes, err := s.Tree(ctx, spaceID, false)
	if err != nil {
		return ProjectMap{}, err
	}

	var projectMap ProjectMap
	for _, node := range nodes {
		if isArea(node.Summary) {
			projectMap.Areas = append(projectMap.Areas, AreaProjects{
				Area:     node.Summary,
				Projects: projectsIn(node.Children),
			})
			continue
		}
		projectMap.Unfiled = append(projectMap.Unfiled, projectsIn([]Node{node})...)
	}
	return projectMap, nil
}

// projectsIn returns the projects among nodes and the nodes below them, in
// tree order; nil when there are none.
func projectsIn(nodes []Node) []Summary {
	var projects []Summary
	for _, node := range nodes {
		if slices.Contains(node.Labels, ProjectLabel) {
			projects = append(projects, node.Summary)
		}
		projects = append(projects, projectsIn(node.Children)...)
	}
	return projects
}
