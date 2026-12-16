package main

import (
	"context"

	"iotbackend/features/commands"
	"iotbackend/features/events"
	"iotbackend/features/machines"
	"iotbackend/features/telemetry"
)

type snapshotPayload struct {
	Machines  []machines.Machine `json:"machines"`
	Machine   *machines.Machine  `json:"machine"`
	Telemetry []telemetry.Sample `json:"telemetry"`
	Events    []events.Event     `json:"events"`
	Commands  []commands.Command `json:"commands"`
}

func buildSnapshot(ctx context.Context, machineID string, machinesService *machines.Service,
	telemetryService *telemetry.Service, eventsService *events.Service,
	commandsService *commands.Service) (any, error) {
	machineList, err := machinesService.List(ctx)
	if err != nil {
		return nil, err
	}
	if machineList == nil {
		machineList = []machines.Machine{}
	}

	selected := selectMachine(machineList, machineID)
	snapshot := snapshotPayload{
		Machines:  machineList,
		Machine:   selected,
		Telemetry: []telemetry.Sample{},
		Events:    []events.Event{},
		Commands:  []commands.Command{},
	}
	if selected == nil {
		return snapshot, nil
	}

	samples, err := telemetryService.History(ctx, selected.ID, 150, nil, nil)
	if err != nil {
		return nil, err
	}
	eventList, err := eventsService.List(ctx, selected.ID, 12)
	if err != nil {
		return nil, err
	}
	commandList, err := commandsService.ListByMachine(ctx, selected.ID, 6)
	if err != nil {
		return nil, err
	}

	snapshot.Telemetry = samples
	snapshot.Events = eventList
	snapshot.Commands = commandList
	return snapshot, nil
}

func selectMachine(machineList []machines.Machine, requested string) *machines.Machine {
	if len(machineList) == 0 {
		return nil
	}
	if requested != "" {
		for i := range machineList {
			if machineList[i].ID == requested {
				return &machineList[i]
			}
		}
	}
	return &machineList[0]
}
