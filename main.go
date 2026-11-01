package main

import (
	"encoding/json"
	"fmt"
	"light-tf/mock"
	"log"
	"os"
	"reflect"
	"slices"
)

type ResourceConfig struct {
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Properties map[string]string `json:"properties"`
	DependsOn  []string          `json:"depends_on"`
}

type StateResource struct {
	LogicalName string            `json:"logical_name"`
	Type        string            `json:"type"`
	RealWorldID string            `json:"real_world_id"`
	Properties  map[string]string `json:"properties"`
	DependsOn   []string          `json:"depends_on"`
}

type State struct {
	Resources []StateResource `json:"resources"`
}

type Action struct {
	Operation string
	Resource  ResourceConfig
}

var plan []Action
var desiredState []ResourceConfig

func loadState() State {
	var state State
	file, err := os.ReadFile("state.json")
	if err != nil {
		return State{} // Return empty state if file doesn't exist
	}

	err = json.Unmarshal(file, &state)
	if err != nil {
		return State{}
	}
	return state
}

func saveState(state State) {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		log.Fatal(err)
	}

	os.WriteFile("state.json", data, 0600)
	fmt.Println("State successfully saved to disk!")
}

// refreshState ONLY cares about things currently in the state file.
func refreshState(stateLoaded State) State {
	var actualState State

	for _, st := range stateLoaded.Resources {
		existing, exists := mock.GetServiceByName(st.LogicalName)

		if !exists {
			fmt.Printf("[REFRESH] Drift detected: %s is missing from cloud.\n", st.LogicalName)
			continue
		}

		actualState.Resources = append(actualState.Resources, StateResource{
			LogicalName: existing.Name,
			Type:        existing.Type,
			RealWorldID: st.RealWorldID,
			Properties:  existing.Properties, // trust the cloud properties
			DependsOn:   st.DependsOn,
		})
	}
	return actualState
}

// visit is our recursive helper for Depth-First Search
func visit(
	node ResourceConfig,
	configMap map[string]ResourceConfig,
	visiting map[string]bool,
	visited map[string]bool,
	sortedState *[]ResourceConfig,
) {
	if visiting[node.Name] {
		log.Fatalf("FATAL ERROR: Cycle detected involving resource: %s", node.Name)
	}
	if visited[node.Name] {
		return
	}

	visiting[node.Name] = true

	for _, depName := range node.DependsOn {
		depNode, exists := configMap[depName]
		if !exists {
			log.Fatalf("FATAL ERROR: Dependency '%s' not found in configuration/state!", depName)
		}
		visit(depNode, configMap, visiting, visited, sortedState)
	}

	visiting[node.Name] = false
	visited[node.Name] = true
	*sortedState = append(*sortedState, node)
}

func arrangeDesired(desiredState []ResourceConfig) []ResourceConfig {
	configMap := make(map[string]ResourceConfig)
	for _, st := range desiredState {
		configMap[st.Name] = st
	}

	visiting := make(map[string]bool)
	visited := make(map[string]bool)
	var sortedState []ResourceConfig

	for _, st := range desiredState {
		visit(st, configMap, visiting, visited, &sortedState)
	}

	return sortedState
}

func getMergedConfigs(desired []ResourceConfig, state State) []ResourceConfig {
	merged := append([]ResourceConfig{}, desired...)

	desiredMap := make(map[string]bool)
	for _, d := range desired {
		desiredMap[d.Name] = true
	}

	for _, st := range state.Resources {
		if !desiredMap[st.LogicalName] {
			merged = append(merged, ResourceConfig{
				Name:      st.LogicalName,
				Type:      st.Type,
				DependsOn: st.DependsOn,
			})
		}
	}
	return merged
}

func planCmd(sortedAll []ResourceConfig, state State) {
	fmt.Println("=== GENERATING PLAN ===")
	plan = []Action{}

	stateMap := make(map[string]StateResource)
	for _, st := range state.Resources {
		stateMap[st.LogicalName] = st
	}

	desiredMap := make(map[string]ResourceConfig)
	for _, d := range desiredState {
		desiredMap[d.Name] = d
	}

	for i := len(sortedAll) - 1; i >= 0; i-- {
		res := sortedAll[i]
		_, isDesired := desiredMap[res.Name]
		_, inState := stateMap[res.Name]

		if inState && !isDesired {
			plan = append(plan, Action{
				Operation: "DELETE",
				Resource:  res,
			})
		}
	}

	for _, res := range sortedAll {
		desired, isDesired := desiredMap[res.Name]
		st, inState := stateMap[res.Name]

		if isDesired {
			if !inState {
				plan = append(plan, Action{Operation: "CREATE", Resource: desired})
			} else {
				if reflect.DeepEqual(desired.Properties, st.Properties) {
					plan = append(plan, Action{Operation: "NO-OP", Resource: desired})
				} else {
					plan = append(plan, Action{Operation: "UPDATE", Resource: desired})
				}
			}
		}
	}

	for _, action := range plan {
		fmt.Printf("[PLAN] %-6s -> %s (%s)\n", action.Operation, action.Resource.Type, action.Resource.Name)
	}
}

func applyCmd(plan []Action, state State) State {
	fmt.Println("\n=== EXECUTING APPLY ===")
	for _, action := range plan {
		if action.Operation == "CREATE" {
			mock_id := mock.AddService(action.Resource.Name, action.Resource.Type, action.Resource.Properties)
			state.Resources = append(state.Resources, StateResource{
				LogicalName: action.Resource.Name,
				Type:        action.Resource.Type,
				RealWorldID: mock_id,
				Properties:  action.Resource.Properties,
				DependsOn:   action.Resource.DependsOn,
			})
			fmt.Printf("[APPLY] Created %s (ID: %s)\n", action.Resource.Name, mock_id)

		} else if action.Operation == "UPDATE" {
			mock.UpdateService(action.Resource.Name, action.Resource.Properties)
			for i := range state.Resources {
				if state.Resources[i].LogicalName == action.Resource.Name {
					state.Resources[i].Properties = action.Resource.Properties
				}
			}
			fmt.Printf("[APPLY] Updated %s\n", action.Resource.Name)

		} else if action.Operation == "DELETE" {
			mock.DeleteService(action.Resource.Name)

			i := slices.IndexFunc(state.Resources, func(s StateResource) bool {
				return s.LogicalName == action.Resource.Name
			})
			if i != -1 {
				state.Resources = slices.Delete(state.Resources, i, i+1)
			}
			fmt.Printf("[APPLY] Deleted %s\n", action.Resource.Name)
		}
	}
	return state
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run main.go [plan|apply]")
		return
	}

	state := loadState()
	file, err := os.ReadFile("code.json")
	if err != nil {
		fmt.Println("Error reading code.json:", err)
		return
	}

	err = json.Unmarshal(file, &desiredState)
	if err != nil {
		fmt.Println("Error parsing JSON:", err)
		return
	}

	cmd := os.Args[1]

	switch cmd {
	case "plan":
		curreState := refreshState(state)
		mergedConfigs := getMergedConfigs(desiredState, curreState)
		sortedState := arrangeDesired(mergedConfigs)
		planCmd(sortedState, curreState)

	case "apply":
		curreState := refreshState(state)
		mergedConfigs := getMergedConfigs(desiredState, curreState)
		sortedState := arrangeDesired(mergedConfigs)
		planCmd(sortedState, curreState)
		updatedState := applyCmd(plan, curreState)
		saveState(updatedState)
	}

	fmt.Println("\n=== FINAL CLOUD STATE ===")
	for _, svc := range mock.GetAllServices() {
		fmt.Printf("- %s (%s): %v\n", svc.Name, svc.Type, svc.Properties)
	}
}
