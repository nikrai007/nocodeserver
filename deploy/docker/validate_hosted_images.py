#!/usr/bin/env python3
"""Validate rendered image-only Compose JSON from stdin without printing secrets."""

import json
import os
import re
import sys


def validate(config):
    services = config.get("services", {})
    required = {"edge", "web", "server", "ncs-db", "authenticator", "auth-db"}
    if set(services) != required:
        raise ValueError("expected the six isolated hosted services")
    if config.get("name") in {"nocodeserver", "ncs-hosted-preview"}:
        raise ValueError("use a separate image-only project name")
    approved_binds = {
        "edge": {"/etc/nginx/templates/default.conf.template", "/etc/ncs-tls"},
        "server": {"/etc/ncs/known_hosts"},
    }
    for name, service in services.items():
        if any(key in service for key in ("build", "develop", "extends")):
            raise ValueError(f"{name}: build/source dependencies are forbidden")
        if not re.fullmatch(r"[^\s@]+@sha256:[0-9a-f]{64}", service.get("image", "")):
            raise ValueError(f"{name}: use an image pinned by SHA-256 digest")
        if name != "edge" and service.get("ports"):
            raise ValueError(f"{name}: backend ports must not be published")
        seen = set()
        for volume in service.get("volumes", []):
            if volume.get("type") != "bind":
                continue
            target = volume.get("target")
            if target not in approved_binds.get(name, set()):
                raise ValueError(f"{name}: source-code or unapproved host bind")
            if not volume.get("read_only") or not os.path.isabs(volume.get("source", "")):
                raise ValueError(f"{name}: configuration binds must be absolute and read-only")
            seen.add(target)
        if seen != approved_binds.get(name, set()):
            raise ValueError(f"{name}: missing required operator configuration bind")
    expected_env = {
        "server": ("NOCODE_CREDENTIAL_ENCRYPTION_KEY", "POSTGRES_PASSWORD",
                   "NCS_SSH_ALLOW_CIDRS", "NCS_SSH_DENY_CIDRS", "NCS_SSH_ALLOWED_PORTS"),
        "authenticator": ("AUTH_SECRET", "DATABASE_URL", "SMTP_PASSWORD", "SMTP_USER"),
        "ncs-db": ("POSTGRES_PASSWORD",),
        "auth-db": ("POSTGRES_PASSWORD",),
    }
    for name, keys in expected_env.items():
        if any(not services[name].get("environment", {}).get(key) for key in keys):
            raise ValueError(f"{name}: missing explicit required configuration")


def main():
    try:
        validate(json.load(sys.stdin))
    except (ValueError, TypeError, AttributeError, KeyError):
        # Do not print parsed documents/errors containing expanded environment data.
        print("Invalid image-only configuration; check image digests, isolated services, "
              "approved read-only binds, and explicit required settings.", file=sys.stderr)
        return 1
    print("Image-only configuration valid: no builds or source mounts.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
