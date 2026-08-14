package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCapabilitiesLockMarshalCanonicalOrderWithoutMutation(t *testing.T) {
	makeCapability := func(
		id CapabilityID,
		component string,
		environment EnvironmentID,
	) RepositoryCapability {
		c := validCapability()
		c.Metadata.ID = id
		c.Metadata.Component = component
		c.Metadata.Environment = environment
		return c
	}

	original := []RepositoryCapability{
		makeCapability(
			CapabilityTestAll,
			"z-service",
			EnvironmentLocal,
		),
		makeCapability(
			CapabilityBuild,
			"a-service",
			EnvironmentLocal,
		),
		makeCapability(
			CapabilityBuild,
			"a-service",
			EnvironmentCI,
		),
	}

	lock := CapabilitiesLock{
		SchemaVersion: CapabilitiesSchemaV1,
		RepositoryFingerprint: Fingerprint{
			Algorithm: "sha256",
			Value:     "abc",
		},
		Capabilities: append(
			[]RepositoryCapability(nil),
			original...,
		),
	}

	data, err := json.Marshal(lock)
	if err != nil {
		t.Fatalf("marshal lock: %v", err)
	}

	var decoded CapabilitiesLock
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal lock: %v", err)
	}

	wantOrder := []CapabilityMetadata{
		{
			ID:          CapabilityBuild,
			Component:   "a-service",
			Environment: EnvironmentCI,
		},
		{
			ID:          CapabilityBuild,
			Component:   "a-service",
			Environment: EnvironmentLocal,
		},
		{
			ID:          CapabilityTestAll,
			Component:   "z-service",
			Environment: EnvironmentLocal,
		},
	}

	if len(decoded.Capabilities) != len(wantOrder) {
		t.Fatalf(
			"got %d capabilities, want %d",
			len(decoded.Capabilities),
			len(wantOrder),
		)
	}

	for i, want := range wantOrder {
		got := decoded.Capabilities[i].Metadata
		if got != want {
			t.Fatalf(
				"capability %d: got %+v, want %+v",
				i,
				got,
				want,
			)
		}
	}

	// MarshalJSON must not reorder the original in-memory slice.
	if !reflect.DeepEqual(lock.Capabilities, original) {
		t.Fatalf(
			"marshal mutated original capabilities order:\ngot:  %+v\nwant: %+v",
			lock.Capabilities,
			original,
		)
	}
}

func TestCapabilitiesLockCompactWireAndLegacyDecode(t *testing.T) {
	capability := validCapability()
	capability.Metadata.Component = "app"
	capability.Metadata.Environment = EnvironmentLocal
	capability.Provenance.Sources = []Evidence{{Path: "package.json", Fingerprint: Fingerprint{Algorithm: "sha256", Value: "source"}}}
	lock := CapabilitiesLock{SchemaVersion: CapabilitiesSchemaV1, RepositoryFingerprint: Fingerprint{Algorithm: "sha256", Value: "repo"}, Capabilities: []RepositoryCapability{capability}}

	compact, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(compact, &shape); err != nil {
		t.Fatal(err)
	}
	if _, ok := shape["evidence"].(map[string]any); !ok {
		t.Fatalf("compact lock should normalize evidence into a table: %s", compact)
	}
	capabilities, ok := shape["capabilities"].(map[string]any)
	if !ok || capabilities["app"] == nil {
		t.Fatalf("compact lock should group entries by component: %s", compact)
	}
	var roundTrip CapabilitiesLock
	if err := json.Unmarshal(compact, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if err := roundTrip.Validate(); err != nil {
		t.Fatalf("compact round trip invalid: %v", err)
	}

	type legacyLock CapabilitiesLock
	legacy, err := json.Marshal(legacyLock(lock))
	if err != nil {
		t.Fatal(err)
	}
	var migrated CapabilitiesLock
	if err := json.Unmarshal(legacy, &migrated); err != nil {
		t.Fatalf("legacy array-form lock should remain readable: %v", err)
	}
	if err := migrated.Validate(); err != nil {
		t.Fatalf("legacy lock decoded invalid: %v", err)
	}
	if len(migrated.Capabilities) != 1 || migrated.Capabilities[0].Metadata.Component != "app" {
		t.Fatalf("legacy lock lost capability: %+v", migrated.Capabilities)
	}
}
