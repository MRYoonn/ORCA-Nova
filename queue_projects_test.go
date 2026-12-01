package main

import "testing"

func TestQueueProjectMetadataPersistsWithExistingJob(t *testing.T) {
	q := mockQueue(t)
	entry := addEntry(t, q, resourceTestRequest("calculation"))
	const name = "Uracil / photochemistry"
	if err := q.saveProjectMetadata(entry.ID, queueProject{Name: name, Tags: "T1", Note: "local research", Favorite: true}); err != nil {
		t.Fatal(err)
	}
	reopened := newJobQueue(q.app, q.path)
	if reopened.Error != "" || len(reopened.Jobs) != 1 {
		t.Fatal(reopened.Error)
	}
	job := reopened.Jobs[0]
	if job.Project == nil || job.Project.Name != name || !job.Project.Favorite || job.State != "Pending" || job.Request.Files[0].Content != entry.Request.Files[0].Content {
		t.Fatalf("%+v", job)
	}
}
