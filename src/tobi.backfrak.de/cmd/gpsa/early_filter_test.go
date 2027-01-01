package main

import (
	"reflect"
	"testing"

	"tobi.backfrak.de/internal/gpsabl"
	"tobi.backfrak.de/internal/gpxbl"
	"tobi.backfrak.de/internal/tcxbl"
)

func TestEarlyStartTimeFilters(t *testing.T) {
	min, err := gpsabl.NewMinStartTimeFilter("2025-01-01")
	if err != nil {
		t.Fatal(err)
	}
	max, err := gpsabl.NewMaxStartTimeFilter("2025-01-02")
	if err != nil {
		t.Fatal(err)
	}
	filters := []gpsabl.TrackFilter{&min, &max}

	// The first track is excluded. The next two start on the inclusive
	// boundaries. The last starts in range but has invalid time data later.
	starts := []string{"2024-12-31T23:59:59Z", "2025-01-01T01:00:00+01:00", "2025-01-02T00:00:00.500Z", "2025-01-01T12:00:00Z"}
	gpx, tcx := "<gpx>", "<TrainingCenterDatabase><Activities>"
	for i, start := range starts {
		end := "2025-01-02T01:00:00Z"
		if i == len(starts)-1 {
			end = "invalid"
		}
		gpx += "<trk><trkseg/><trkseg><trkpt><time>" + start + "</time></trkpt>" +
			"<trkpt><time>" + end + "</time></trkpt></trkseg></trk>"
		// Neither Activity.Id nor Lap.StartTime determines a dense lap's start.
		tcx += `<Activity><Id>ride</Id><Lap StartTime="2020-01-01T00:00:00Z"><Track>` +
			"<Trackpoint><Time>" + start + "</Time></Trackpoint>" +
			"<Trackpoint><Time>" + end + "</Time></Trackpoint></Track></Lap></Activity>"
	}

	for _, input := range []gpsabl.InputFile{
		{Type: gpxbl.GpxBuffer, Name: "ride.gpx", Buffer: []byte(gpx + "</gpx>")},
		{Type: tcxbl.TcxBuffer, Name: "ride.tcx", Buffer: []byte(tcx + "</Activities></TrainingCenterDatabase>")},
	} {
		reader, err := getReader(input)
		if err != nil {
			t.Fatal(err)
		}
		full, err := reader.ReadTracks(gpsabl.NO, 0.3, 10)
		if err != nil {
			t.Fatal(err)
		}
		early, err := reader.ReadTracks(gpsabl.NO, 0.3, 10, filters...)
		if err != nil {
			t.Fatal(err)
		}
		if len(early.Tracks) != 3 {
			t.Errorf("%s: expected 3 candidates before final filtering, got %d", input.Name, len(early.Tracks))
		}
		want := gpsabl.FilterTrackFile(full, filters)
		got := gpsabl.FilterTrackFile(early, filters)
		if len(got.Tracks) != 2 || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: prefiltering changed the final result", input.Name)
		}
	}
}

func TestRejectedTrackIsNotAnEmptyFile(t *testing.T) {
	max, err := gpsabl.NewMaxStartTimeFilter("2024-01-01")
	if err != nil {
		t.Fatal(err)
	}
	gpx := []byte("<gpx><trk><trkseg><trkpt><time>2025-01-01T00:00:00Z</time></trkpt></trkseg></trk></gpx>")
	file, err := gpxbl.ReadBuffer(gpx, "late.gpx", gpsabl.NO, 0.3, 10, &max)
	if err != nil || len(file.Tracks) != 0 {
		t.Fatalf("expected an excluded track without an error, got %d tracks and %v", len(file.Tracks), err)
	}
	if _, err := gpxbl.ReadBuffer(gpx, "late.gpx", gpsabl.NO, -1, 10, &max); err == nil {
		t.Error("excluded track hid a negative speed parameter")
	}
}

func TestExcludedActivityPreservesSparseLapErrors(t *testing.T) {
	min, err := gpsabl.NewMinStartTimeFilter("2025-01-01")
	if err != nil {
		t.Fatal(err)
	}
	tcx := []byte(`<TrainingCenterDatabase><Activities><Activity><Id>ride</Id>
		<Lap><Track>
			<Trackpoint><Time>2024-01-01T00:00:00Z</Time></Trackpoint>
			<Trackpoint><Time>2024-01-01T00:01:00Z</Time></Trackpoint>
		</Track></Lap><Lap StartTime="invalid"/>
	</Activity></Activities></TrainingCenterDatabase>`)
	if _, err := tcxbl.ReadBuffer(tcx, "bad.tcx", gpsabl.NO, 0.3, 10, &min); err == nil {
		t.Error("excluded activity hid an invalid lap start time")
	}
}
