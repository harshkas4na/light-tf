package mock

import (
	"fmt"
	"math/rand"
	"slices"
)

type Resource struct {
	Name       string
	Type       string
	Properties map[string]string
}

var services []Resource

func GetAllServices() []Resource {
	return services
}

func AddService(name string, resType string, properties map[string]string) string {
	mock_id := fmt.Sprintf("mock-id-%x", rand.Intn(100))
	services = append(services, Resource{
		Name:       name,
		Type:       resType,
		Properties: properties,
	})
	return mock_id
}

func DeleteService(name string) {
	i := slices.IndexFunc(services, func(s Resource) bool {
		return s.Name == name
	})

	// Safety check to prevent panic if index is not found (-1)
	if i != -1 {
		services = slices.Delete(services, i, i+1)
	}
}

func GetServiceByName(name string) (Resource, bool) {
	for _, svc := range services {
		if svc.Name == name {
			return svc, true
		}
	}
	return Resource{}, false
}

func UpdateService(name string, newProperties map[string]string) {
	for i := range services {
		if services[i].Name == name {
			services[i].Properties = newProperties
		}
	}
}
