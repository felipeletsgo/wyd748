package game

import (
	"strings"
	"testing"
)

func TestStartCriticalPersistenceReusesClusterOwner(t *testing.T) {
	owner := &criticalPersistenceOwner{}
	cluster := &ChannelCluster{owner: owner}
	w := inlineWorld(&World{cluster: cluster, channel: 2})

	if err := w.startCriticalPersistence(); err != nil {
		t.Fatal(err)
	}
	if w.criticalWrites != owner || cluster.active != w || owner.activeWorld != w {
		t.Fatal("world did not enter the cluster's shared persistence owner")
	}
}

func TestStartCriticalPersistenceRejectsInvalidQueueBounds(t *testing.T) {
	w := &World{
		store:                       &activatedTestStore{},
		criticalPersistenceWorkers:  2,
		criticalPersistenceCapacity: 1,
	}

	err := w.startCriticalPersistence()
	if err == nil || !strings.Contains(err.Error(), "invalid store, worker count or capacity") {
		t.Fatalf("invalid worker/capacity pair error=%v", err)
	}
	if w.criticalWrites != nil {
		t.Fatal("invalid queue bounds installed a persistence owner")
	}
}

func TestStartCriticalPersistenceInstallsOwnerIntoEmptyCluster(t *testing.T) {
	cluster := &ChannelCluster{}
	w := inlineWorld(&World{
		store:                       &activatedTestStore{},
		cluster:                     cluster,
		channel:                     3,
		criticalPersistenceWorkers:  1,
		criticalPersistenceCapacity: 1,
	})

	if err := w.startCriticalPersistence(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		w.criticalWrites.queue.closeAdmission()
		<-w.criticalWrites.queue.stopped
	})
	if w.criticalWrites == nil || w.criticalWrites.versioned != nil ||
		cluster.owner != w.criticalWrites || cluster.active != w || w.criticalWrites.activeWorld != w {
		t.Fatal("new cluster owner was not installed or entered consistently")
	}
}
