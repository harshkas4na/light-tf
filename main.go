package main

import (
	"encoding/json"
	"fmt"
	"light-tf/mock"
	"log"
	"os"
	"reflect"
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
// It asks the mock cloud: "Do you still have this?"
func refreshState(stateLoaded State) State {
	var actualState State

	for _, st := range stateLoaded.Resources {
		existing, exists := mock.GetServiceByName(st.LogicalName)

		if !exists {
			// it was deleted manually in the cloud. We skip adding it dropping it from state.
			fmt.Printf("[REFRESH] Drift detected: %s is missing from cloud.\n", st.LogicalName)
			continue
		}

		actualState.Resources = append(actualState.Resources, StateResource{
			LogicalName: existing.Name,
			Type:        existing.Type,
			RealWorldID: st.RealWorldID,
			Properties:  existing.Properties, // trust the cloud properties
		})
	}
	return actualState
}

// func arrangeDesired(desiredState []ResourceConfig) []ResourceConfig {
// 	var arrangeDesiredState []ResourceConfig

// 	desiredDeps := make(map[string][]string)
// 	configMap := make(map[string]ResourceConfig)

// 	for _, st := range desiredState {
// 		desiredDeps[st.Name] = st.DependsOn
// 		configMap[st.Name] = st
// 	}

// 	for len(arrangeDesiredState) < len(desiredState) {
// 		var resolvedThisRound string

// 		for name, deps := range desiredDeps {
// 			if len(deps) == 0 {
// 				resolvedThisRound = name
// 				break
// 			}
// 		}

// 		if resolvedThisRound == "" {
// 			log.Fatal("Cycle detected")
// 		}

// 		arrangeDesiredState = append(arrangeDesiredState, configMap[resolvedThisRound])
// 		delete(desiredDeps, resolvedThisRound)

// 		for name, deps := range desiredDeps {
// 			var newDeps []string

// 			for _, d := range deps {
// 				if d != resolvedThisRound {
// 					newDeps = append(newDeps, d)
// 				}
// 			}

// 			desiredDeps[name] = newDeps
// 		}
// 	}

// 	return arrangeDesiredState
// }

// // visit is our recursive helper for Depth-First Search
func visit(
	node ResourceConfig,
	configMap map[string]ResourceConfig,
	visiting map[string]bool,
	visited map[string]bool,
	sortedState *[]ResourceConfig,
) {
	// Rule A: Cycle Detection
	if visiting[node.Name] {
		log.Fatalf("FATAL ERROR: Cycle detected involving resource: %s", node.Name)
	}

	// Rule B: Already processed
	if visited[node.Name] {
		return
	}

	// Rule C: Mark as currently exploring
	visiting[node.Name] = true

	// Rule D: Drill down into dependencies first
	for _, depName := range node.DependsOn {
		depNode, exists := configMap[depName]
		if !exists {
			log.Fatalf("FATAL ERROR: Dependency '%s' not found in configuration!", depName)
		}
		// Recursively call visit for the dependency
		visit(depNode, configMap, visiting, visited, sortedState)
	}

	// Rule E: Finished exploring dependencies. Mark as done and append!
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

func planCmd(desiredState []ResourceConfig, state State) {
	fmt.Println("=== GENERATING PLAN ===")
	// Reset plan in case we run this multiple times
	plan = []Action{}

	// Create a map for instant lookups instead of nested loops
	stateMap := make(map[string]StateResource)
	for _, st := range state.Resources {
		stateMap[st.LogicalName] = st
	}

	for _, desired := range desiredState {
		// Look up the resource in our state map
		st, exists := stateMap[desired.Name]

		if !exists {
			plan = append(plan, Action{Operation: "CREATE", Resource: desired})
		} else {
			if reflect.DeepEqual(desired.Properties, st.Properties) {
				plan = append(plan, Action{Operation: "NO-OP", Resource: desired})
			} else {
				plan = append(plan, Action{Operation: "UPDATE", Resource: desired})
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
			})
			fmt.Printf("[APPLY] Created %s (ID: %s)\n", action.Resource.Name, mock_id)

		} else if action.Operation == "UPDATE" {
			mock.UpdateService(action.Resource.Name, action.Resource.Properties)

			// We must also update the properties in our state memory!
			for i := range state.Resources {
				if state.Resources[i].LogicalName == action.Resource.Name {
					state.Resources[i].Properties = action.Resource.Properties
				}
			}
			fmt.Printf("[APPLY] Updated %s\n", action.Resource.Name)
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
		sortedState := arrangeDesired(desiredState) // Catch the return value!
		planCmd(sortedState, curreState)

	case "apply":
		curreState := refreshState(state)
		sortedState := arrangeDesired(desiredState) // Catch the return value!
		planCmd(sortedState, curreState)
		updatedState := applyCmd(plan, curreState)
		saveState(updatedState)
	}

	fmt.Println("\n=== FINAL CLOUD STATE ===")
	for _, svc := range mock.GetAllServices() {
		fmt.Printf("- %s (%s): %v\n", svc.Name, svc.Type, svc.Properties)
	}
}
