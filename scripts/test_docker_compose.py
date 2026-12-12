#!/usr/bin/env python3
"""Validate the normalized Docker Compose configuration without third-party packages."""
import json
import sys
import unittest
from pathlib import Path


def validate_config(config):
    services = config.get("services")
    if not isinstance(services, dict) or set(services) != {"music-service"}:
        raise ValueError("Compose must contain exactly one music-service")
    service = services["music-service"]

    required_scalars = {
        "platform": "linux/amd64",
        "restart": "unless-stopped",
        "stop_grace_period": "30s",
    }
    for key, expected in required_scalars.items():
        if service.get(key) != expected:
            raise ValueError(f"{key} must be {expected!r}")
    for key in ("init", "read_only"):
        if service.get(key) is not True:
            raise ValueError(f"{key} must be true")

    if "ALL" not in service.get("cap_drop", []):
        raise ValueError("all Linux capabilities must be dropped")
    if "no-new-privileges:true" not in service.get("security_opt", []):
        raise ValueError("no-new-privileges must be enabled")

    env = service.get("environment", {})
    expected_env = {
        "HOST": "0.0.0.0",
        "PORT": "8010",
        "DATABASE_PATH": "/data/library.db",
        "MUSIC_DIR": "/music",
        "TMP_DIR": "/tmp_downloads",
        "YTDLP_COOKIES_PATH": "/run/secrets/yt-dlp-cookies.txt",
        "YTDLP_TMP_DIR": "/yt-dlp-tmp",
    }
    for key, expected in expected_env.items():
        if str(env.get(key, "")) != expected:
            raise ValueError(f"environment {key} must be {expected!r}")

    tmpfs = service.get("tmpfs", [])
    if not any(str(entry).startswith("/tmp:") and "noexec" in str(entry) for entry in tmpfs):
        raise ValueError("/tmp must remain a noexec tmpfs")
    if not any(str(entry).startswith("/yt-dlp-tmp:") and "exec" in str(entry) and "noexec" not in str(entry) for entry in tmpfs):
        raise ValueError("yt-dlp requires a dedicated executable tmpfs")

    ports = service.get("ports", [])
    if not any(str(port.get("published")) == "8010" and int(port.get("target", 0)) == 8010
               for port in ports):
        raise ValueError("default published port must be 8010:8010")

    volumes = service.get("volumes", [])
    targets = {volume.get("target") for volume in volumes}
    if targets != {"/data", "/music", "/tmp_downloads"}:
        raise ValueError("exactly the three persistent mounts /data, /music and /tmp_downloads are required")
    for volume in volumes:
        if volume.get("type") != "bind" or volume.get("bind", {}).get("create_host_path") is not False:
            raise ValueError(f"{volume.get('target')} must be a pre-created bind mount")

    build_args = service.get("build", {}).get("args", {})
    if str(build_args.get("APP_UID")) != "10001" or str(build_args.get("APP_GID")) != "10001":
        raise ValueError("default build UID/GID must be non-root 10001:10001")


class ComposeConfigTests(unittest.TestCase):
    def fixture(self):
        return {
            "services": {
                "music-service": {
                    "platform": "linux/amd64",
                    "restart": "unless-stopped",
                    "stop_grace_period": "30s",
                    "init": True,
                    "read_only": True,
                    "cap_drop": ["ALL"],
                    "security_opt": ["no-new-privileges:true"],
                    "environment": {
                        "HOST": "0.0.0.0", "PORT": "8010",
                        "DATABASE_PATH": "/data/library.db", "MUSIC_DIR": "/music",
                        "TMP_DIR": "/tmp_downloads",
                        "YTDLP_COOKIES_PATH": "/run/secrets/yt-dlp-cookies.txt",
                        "YTDLP_TMP_DIR": "/yt-dlp-tmp",
                    },
                    "ports": [{"published": "8010", "target": 8010}],
                    "volumes": [
                        {"type": "bind", "target": target, "bind": {"create_host_path": False}}
                        for target in ("/data", "/music", "/tmp_downloads")
                    ],
                    "tmpfs": ["/tmp:rw,noexec,nosuid,nodev,size=1g,mode=1777", "/yt-dlp-tmp:rw,nosuid,nodev,exec,size=256m,mode=1777"],
                    "build": {"args": {"APP_UID": "10001", "APP_GID": "10001"}},
                }
            }
        }

    def test_valid_config(self):
        validate_config(self.fixture())

    def test_extra_service_rejected(self):
        config = self.fixture()
        config["services"]["nginx"] = {}
        with self.assertRaises(ValueError):
            validate_config(config)

    def test_missing_persistent_mount_rejected(self):
        config = self.fixture()
        config["services"]["music-service"]["volumes"].pop()
        with self.assertRaises(ValueError):
            validate_config(config)

    def test_root_or_unhardened_service_rejected(self):
        config = self.fixture()
        config["services"]["music-service"]["read_only"] = False
        with self.assertRaises(ValueError):
            validate_config(config)


def main():
    if len(sys.argv) == 2 and sys.argv[1] == "--self-test":
        unittest.main(argv=[sys.argv[0]])
        return
    if len(sys.argv) != 2:
        raise SystemExit("usage: test_docker_compose.py <docker-compose-config.json>")
    validate_config(json.loads(Path(sys.argv[1]).read_text(encoding="utf-8")))
    print("Docker Compose normalized configuration: PASS")


if __name__ == "__main__":
    main()
