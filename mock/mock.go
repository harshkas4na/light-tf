package mock

import (
	"fmt"
	"math/rand"
)

type Resource struct {
	Name       string
	Type       string
	Properties map[string]string
}

var services []Resource

// Get all resources in the fake cloud
func GetAllServices() []Resource {
	return services
}

// Add a brand new service to the cloud
func AddService(name string, resType string, properties map[string]string) string {
	mock_id := fmt.Sprintf("mock-id-%x", rand.Intn(100))
	services = append(services, Resource{
		Name:       name,
		Type:       resType,
		Properties: properties,
	})

	return mock_id
}

// Safely check if a service exists.
// Returns the Resource and a boolean (true if found, false if not)
func GetServiceByName(name string) (Resource, bool) {
	for _, svc := range services {
		if svc.Name == name {
			return svc, true
		}
	}
	return Resource{}, false
}

// Overwrite the properties of an existing service
func UpdateService(name string, newProperties map[string]string) {
	// We use the index (i) to safely modify the original slice
	for i := range services {
		if services[i].Name == name {
			services[i].Properties = newProperties
		}
	}
}
