package tcxbl

import (
	"sort"
	"strconv"
	"time"

	"tobi.backfrak.de/internal/gpsabl"
)

// Copyright 2019 by tobi@backfrak.de. All
// rights reserved. Use of this source code is governed
// by a BSD-style license that can be found in the
// LICENSE file.

// ConvertTcx - Convert a tcxbl.Tcx to a gpsabl.TrackFile
func ConvertTcx(tcx Tcx, filePath string, correction gpsabl.CorrectionParameter, minimalMovingSpeed float64, minimalStepHight float64, filters ...gpsabl.TrackFilter) (gpsabl.TrackFile, error) {

	res := gpsabl.NewTrackFile(filePath)
	canSkip := len(filters) != 0 && minimalMovingSpeed >= 0 && minimalStepHight >= 0 && gpsabl.CheckValidCorrectionParameters(correction)

	for _, activityArray := range tcx.ActivityArray {
		for _, activity := range activityArray.Activities {
			if canSkip && excludedActivity(activity, filters) {
				continue
			}
			track, err := convertActivity(activity, correction, minimalMovingSpeed, minimalStepHight)
			if err != nil {
				return gpsabl.TrackFile{}, err
			}
			res.Tracks = append(res.Tracks, track)
		}
	}
	res.NumberOfTracks = len(res.Tracks)
	gpsabl.FillTrackFileValues(&res)

	return res, nil
}

func excludedActivity(activity Activity, filters []gpsabl.TrackFilter) bool {
	if len(activity.Laps) == 0 {
		return false
	}
	for _, lap := range activity.Laps {
		// Sparse laps use a separate conversion path that parses StartTime
		// and can return an error even if the activity would be excluded.
		if len(lap.Tracks) == 0 || len(lap.Tracks[0].Trackpoints) < 2 {
			return false
		}
	}
	return gpsabl.ExcludedByStartTime(activity.Laps[0].Tracks[0].Trackpoints[0].Time, filters)
}

func convertActivity(activity Activity, correction gpsabl.CorrectionParameter, minimalMovingSpeed float64, minimalStepHight float64) (gpsabl.Track, error) {

	res := gpsabl.Track{}
	for _, lap := range activity.Laps {
		seg, err := convertLap(lap, correction, minimalMovingSpeed, minimalStepHight)
		if err != nil {
			return gpsabl.Track{}, err
		}
		res.TrackSegments = append(res.TrackSegments, seg)
	}
	res.Name = activity.ID
	res.NumberOfSegments = len(res.TrackSegments)
	gpsabl.FillTrackValues(&res)

	return res, nil
}

func convertLap(lap Lap, correction gpsabl.CorrectionParameter, minimalMovingSpeed float64, minimalStepHight float64) (gpsabl.TrackSegment, error) {
	res := gpsabl.TrackSegment{}

	if len(lap.Tracks) > 0 && len(lap.Tracks[0].Trackpoints) > 1 {
		trackPoints := []Trackpoint{}
		for _, track := range lap.Tracks {
			for _, trackPoint := range track.Trackpoints {
				trackPoints = append(trackPoints, trackPoint)
			}
		}
		retArr, err := convertTrackpoints(trackPoints, correction, minimalMovingSpeed, minimalStepHight)
		if err != nil {
			return gpsabl.TrackSegment{}, err
		}
		res.TrackPoints = retArr
		gpsabl.FillTrackSegmentValues(&res)
	} else {
		t, tErr := time.Parse(time.RFC3339, lap.StartTime)
		if tErr != nil {
			return gpsabl.TrackSegment{}, tErr

		}
		res.StartTime = t
		d, dErr := strconv.ParseFloat(lap.DistanceMeters, 64)
		if dErr != nil {
			return gpsabl.TrackSegment{}, tErr
		}
		res.Distance = d
		res.HorizontalDistance = d
		m, mErr := strconv.ParseFloat(lap.TotalTimeSeconds, 64)
		if mErr != nil {
			return gpsabl.TrackSegment{}, tErr
		}
		res.MovingTime = time.Duration(m * float64(time.Second))
		res.EndTime = res.StartTime.Add(res.MovingTime)
		res.TimeDataValid = true
	}

	return res, nil
}

func convertTrackpoints(points []Trackpoint, correction gpsabl.CorrectionParameter, minimalMovingSpeed float64, minimalStepHight float64) ([]gpsabl.TrackPoint, error) {
	var ret []gpsabl.TrackPoint

	pointCount := len(points)
	if pointCount > 10 { // I think it makes only sense to use go routines for tracks with more then 10 points
		c := make(chan gpsabl.TrackPoint, pointCount)
		pointCounter := 0
		for i, point := range points {
			go goConvertPointDistance(point, i, &points, pointCount, c)

		}
		for pnt := range c {
			ret = append(ret, pnt)
			pointCounter++
			if pointCounter == pointCount {
				close(c)
			}
		}
	} else {
		for i, point := range points {
			pnt := convertPointDistance(point, i, &points, pointCount)
			ret = append(ret, pnt)
		}
	}

	sort.Slice(ret, func(i, j int) bool {
		return ret[i].Number < ret[j].Number
	})

	err := gpsabl.FillValuesTrackPointArray(ret, correction, minimalMovingSpeed, minimalStepHight)
	if err != nil {
		return nil, err
	}

	return ret, nil
}

func goConvertPointDistance(point Trackpoint, i int, pnts *[]Trackpoint, pointCount int, c chan gpsabl.TrackPoint) {

	c <- convertPointDistance(point, i, pnts, pointCount)
}

func convertPointDistance(point Trackpoint, i int, pnts *[]Trackpoint, pointCount int) gpsabl.TrackPoint {
	pnt := convertBasicPointValues(point)
	pnt.Number = i
	points := *pnts

	if i == 0 && pointCount > 1 {
		pntNext := convertBasicPointValues(points[i+1])
		gpsabl.FillDistancesTrackPoint(&pnt, gpsabl.TrackPoint{}, pntNext)
	}

	if i > 0 && i < pointCount-1 {
		pntNext := convertBasicPointValues(points[i+1])
		pntBefore := convertBasicPointValues(points[i-1])
		gpsabl.FillDistancesTrackPoint(&pnt, pntBefore, pntNext)
	}

	if i == pointCount-1 && pointCount > 1 {
		pntBefore := convertBasicPointValues(points[i-1])
		gpsabl.FillDistancesTrackPoint(&pnt, pntBefore, gpsabl.TrackPoint{})
	}

	return pnt
}

func convertBasicPointValues(point Trackpoint) gpsabl.TrackPoint {
	pnt := gpsabl.TrackPoint{}
	pnt.Latitude = point.Position.LatitudeDegrees
	pnt.Longitude = point.Position.LongitudeDegrees
	pnt.Elevation = point.AltitudeMeters

	if point.Time == "" {
		pnt.TimeValid = false
	} else {

		t, err := time.Parse(time.RFC3339, point.Time)

		// In case the time stamp of the track point is not in the specified format, it is not valid
		if err != nil {
			pnt.TimeValid = false
			return pnt
		}

		pnt.TimeValid = true
		pnt.Time = t
	}

	return pnt
}
