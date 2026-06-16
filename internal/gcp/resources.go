package gcp

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	compute "cloud.google.com/go/compute/apiv1"
	"cloud.google.com/go/compute/apiv1/computepb"
	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"
	run "cloud.google.com/go/run/apiv2"
	"cloud.google.com/go/run/apiv2/runpb"
	"google.golang.org/api/iterator"
)

// Resource is a thing the user can pick from the sidebar to view its logs.
type Resource struct {
	Kind     ResourceKind
	Name     string // display name (service name or instance name)
	FilterID string // value used in the log filter (service name or instance id)
	Detail   string // region / zone / status, shown dimmed
}

// Project is a selectable GCP project.
type Project struct {
	ID          string
	DisplayName string
}

// ListCloudRun returns all Cloud Run services across regions for a project.
func ListCloudRun(ctx context.Context, projectID string) ([]Resource, error) {
	c, err := run.NewServicesClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("cloud run client: %w", err)
	}
	defer c.Close()

	// "-" aggregates across all locations (same as `gcloud run services list`).
	parent := fmt.Sprintf("projects/%s/locations/-", projectID)
	it := c.ListServices(ctx, &runpb.ListServicesRequest{Parent: parent})

	var out []Resource
	for {
		svc, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return out, fmt.Errorf("list services: %w", err)
		}
		name := lastSegment(svc.GetName())
		out = append(out, Resource{
			Kind:     KindCloudRun,
			Name:     name,
			FilterID: name,
			Detail:   regionFromName(svc.GetName()),
		})
	}
	sortResources(out)
	return out, nil
}

// ListGCE returns all Compute Engine instances across zones for a project.
func ListGCE(ctx context.Context, projectID string) ([]Resource, error) {
	c, err := compute.NewInstancesRESTClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("compute client: %w", err)
	}
	defer c.Close()

	it := c.AggregatedList(ctx, &computepb.AggregatedListInstancesRequest{Project: projectID})

	var out []Resource
	for {
		pair, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return out, fmt.Errorf("list instances: %w", err)
		}
		if pair.Value == nil {
			continue
		}
		for _, inst := range pair.Value.Instances {
			out = append(out, Resource{
				Kind:     KindGCE,
				Name:     inst.GetName(),
				FilterID: strconv.FormatUint(inst.GetId(), 10),
				Detail:   fmt.Sprintf("%s · %s", lastSegment(inst.GetZone()), strings.ToLower(inst.GetStatus())),
			})
		}
	}
	sortResources(out)
	return out, nil
}

// ListProjects returns active projects the caller can see.
func ListProjects(ctx context.Context) ([]Project, error) {
	c, err := resourcemanager.NewProjectsClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("resource manager client: %w", err)
	}
	defer c.Close()

	it := c.SearchProjects(ctx, &resourcemanagerpb.SearchProjectsRequest{})
	var out []Project
	for {
		p, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return out, fmt.Errorf("search projects: %w", err)
		}
		if p.GetState() != resourcemanagerpb.Project_ACTIVE {
			continue
		}
		out = append(out, Project{ID: p.GetProjectId(), DisplayName: p.GetDisplayName()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func sortResources(r []Resource) {
	sort.Slice(r, func(i, j int) bool { return r[i].Name < r[j].Name })
}

func lastSegment(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

// regionFromName extracts the location from "projects/P/locations/L/services/S".
func regionFromName(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		if p == "locations" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
