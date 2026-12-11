//go:build kex36fixture

// Test-only seed data for the real-backend Playwright staging scenario.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"

	"music-manager/internal/db"
	"music-manager/internal/features/downloader"
	"music-manager/internal/services/resolver"
)

func main() {
	if len(os.Args) != 3 || (os.Args[1] != "seed" && os.Args[1] != "inspect") {
		log.Fatal("usage: kex36-fixture seed|inspect DATABASE")
	}
	database, err := db.Open(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()
	if os.Args[1] == "inspect" {
		rows, err := database.Conn().QueryContext(context.Background(), "SELECT file_path FROM tracks ORDER BY file_path")
		if err != nil {
			log.Fatal(err)
		}
		paths := []string{}
		for rows.Next() {
			var path string
			if err := rows.Scan(&path); err != nil {
				log.Fatal(err)
			}
			paths = append(paths, path)
		}
		if err := rows.Err(); err != nil {
			log.Fatal(err)
		}
		rows.Close()
		var readyJobs int
		if err := database.Conn().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM download_jobs WHERE status='READY'").Scan(&readyJobs); err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(struct {
			Tracks    []string `json:"tracks"`
			ReadyJobs int      `json:"ready_jobs"`
		}{paths, readyJobs}); err != nil {
			log.Fatal(err)
		}
		return
	}
	jobID := "job-kex36"
	album := "Staged Album"
	artist := "Artist"
	tracks := make([]resolver.ResolvedTrack, 2)
	for i, title := range []string{"First", "Second"} {
		path := jobID + "/converted/" + string(rune('1'+i)) + ".mp3"
		tracks[i] = resolver.ResolvedTrack{
			TrackID: jobID + "-" + string(rune('1'+i)), TrackNumber: i + 1,
			DiscNumber: 1, Title: title, Artist: artist, Album: album,
			AlbumArtist: artist, AudioSourceURL: "https://soundcloud.com/test/" + title,
			ConvertedPath: &path, Status: "ready",
		}
	}
	job := &downloader.Job{
		ID: jobID, Status: downloader.StatusReady, Source: "soundcloud",
		URL: "https://soundcloud.com/test/album", Progress: 100,
		TotalTracks: 2, CompletedTracks: 2, AlbumTitle: &album,
		ArtistName: &artist, Tracks: tracks,
	}
	if err := downloader.NewRepository(database.Conn()).CreateJob(context.Background(), job); err != nil {
		log.Fatal(err)
	}
}
