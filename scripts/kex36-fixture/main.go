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
	if len(os.Args) < 3 {
		log.Fatal("usage: kex36-fixture seed|seed-queue|seed-redownload|seed-owned|inspect DATABASE [arguments]")
	}
	command := os.Args[1]
	if (command != "seed" && command != "seed-queue" && command != "seed-redownload" && command != "seed-owned" && command != "inspect") ||
		(command == "seed-redownload" && len(os.Args) != 5) ||
		(command == "seed-owned" && len(os.Args) != 5) ||
		(command != "seed-redownload" && command != "seed-owned" && len(os.Args) != 3) {
		log.Fatal("invalid fixture command")
	}
	database, err := db.Open(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()
	if command == "inspect" {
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
		jobsRows, err := database.Conn().QueryContext(context.Background(), "SELECT id, status FROM download_jobs ORDER BY id")
		if err != nil {
			log.Fatal(err)
		}
		jobs := map[string]string{}
		for jobsRows.Next() {
			var id, status string
			if err := jobsRows.Scan(&id, &status); err != nil {
				log.Fatal(err)
			}
			jobs[id] = status
		}
		if err := jobsRows.Err(); err != nil {
			log.Fatal(err)
		}
		jobsRows.Close()
		genreRows, err := database.Conn().QueryContext(context.Background(), "SELECT t.file_path, g.name FROM tracks t JOIN track_genres tg ON tg.track_id=t.id JOIN genres g ON g.id=tg.genre_id ORDER BY t.file_path, g.name")
		if err != nil {
			log.Fatal(err)
		}
		genres := map[string][]string{}
		for genreRows.Next() {
			var path, genre string
			if err := genreRows.Scan(&path, &genre); err != nil {
				log.Fatal(err)
			}
			genres[path] = append(genres[path], genre)
		}
		if err := genreRows.Err(); err != nil {
			log.Fatal(err)
		}
		genreRows.Close()
		var readyJobs int
		if err := database.Conn().QueryRowContext(context.Background(), "SELECT COUNT(*) FROM download_jobs WHERE status='READY'").Scan(&readyJobs); err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(struct {
			Tracks    []string            `json:"tracks"`
			ReadyJobs int                 `json:"ready_jobs"`
			Jobs      map[string]string   `json:"jobs"`
			Genres    map[string][]string `json:"genres"`
		}{paths, readyJobs, jobs, genres}); err != nil {
			log.Fatal(err)
		}
		return
	}
	repo := downloader.NewRepository(database.Conn())
	if command == "seed-owned" {
		ownerID, jobID := os.Args[3], os.Args[4]
		if ownerID == "" || jobID == "" {
			log.Fatal("seed-owned requires an owner ID and job ID")
		}
		album, artist := "Album", "Artist"
		convertedPath := jobID + "/converted/1.mp3"
		job := &downloader.Job{
			ID: jobID, OwnerUserID: ownerID, Status: downloader.StatusReady,
			Source: "soundcloud", URL: "https://soundcloud.com/test/" + jobID,
			Progress: 100, TotalTracks: 1, CompletedTracks: 1,
			AlbumTitle: &album, ArtistName: &artist,
			Tracks: []resolver.ResolvedTrack{{
				TrackID: jobID + "-1", TrackNumber: 1, DiscNumber: 1,
				Title: "Song", Artist: artist, Album: album, AlbumArtist: artist,
				AudioSourceURL: "https://soundcloud.com/test/" + jobID,
				ConvertedPath: &convertedPath, Status: "ready",
			}},
		}
		if err := repo.CreateJob(context.Background(), job); err != nil {
			log.Fatal(err)
		}
		return
	}
	if command == "seed-queue" {
		for _, item := range []struct {
			id     string
			status downloader.JobStatus
		}{
			{"job-cancel", downloader.StatusWaitingSource},
			{"job-retry", downloader.StatusError},
			{"job-clear", downloader.StatusReady},
		} {
			album, artist := item.id, "Artist"
			job := &downloader.Job{ID: item.id, Status: item.status, Source: "soundcloud",
				URL:        "https://soundcloud.com/test/" + item.id,
				AlbumTitle: &album, ArtistName: &artist, TotalTracks: 1}
			if err := repo.CreateJob(context.Background(), job); err != nil {
				log.Fatal(err)
			}
		}
		return
	}
	if command == "seed-redownload" {
		album, artist := "Replacement", "Artist"
		folder, originalHash := os.Args[3], os.Args[4]
		path := "job-redownload/converted/1.mp3"
		job := &downloader.Job{ID: "job-redownload", Status: downloader.StatusReady,
			Source: "redownload", URL: "https://soundcloud.com/test/replacement",
			IsRedownload: true, TargetAlbumPath: &folder, Progress: 100,
			AlbumTitle: &album, ArtistName: &artist, TotalTracks: 1, CompletedTracks: 1,
			RedownloadTargets: []downloader.RedownloadTarget{{TrackID: "replacement-1", LibraryPath: folder + "/01. Song.mp3", OriginalHash: originalHash}},
			Tracks: []resolver.ResolvedTrack{{TrackID: "replacement-1", Title: "Replacement", Artist: artist,
				Album: album, TrackNumber: 1, DiscNumber: 1, Status: "ready", ConvertedPath: &path}},
		}
		if err := repo.CreateJob(context.Background(), job); err != nil {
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
	if err := repo.CreateJob(context.Background(), job); err != nil {
		log.Fatal(err)
	}
}
