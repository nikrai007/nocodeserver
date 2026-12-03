#!/usr/bin/env python3
"""Start the authenticated single-owner NCS deployment without logging secrets."""
import argparse
import getpass
import os
from pathlib import Path
import subprocess
import sys


def deployment_command(env_file: Path) -> list[str]:
    if not env_file.is_file():
        raise ValueError("Existing deployment environment file not found; provide --env-file.")
    compose = Path(__file__).with_name("docker-compose.ai-secure.yml")
    return ["docker", "compose", "--env-file", str(env_file.resolve()), "-f", str(compose.resolve())]


def launch(env_file: Path, username: str, password: str, hosts: str) -> None:
    command = deployment_command(env_file)
    if not username.strip() or ":" in username or any(c in username for c in "\r\n"):
        raise ValueError("Use a nonempty login name without colons or line breaks.")
    if len(password) < 16 or any(c in password for c in "\r\n"):
        raise ValueError("NCS login password must have at least 16 characters and no line breaks.")
    if not hosts.strip() or any(c in hosts for c in "\r\n"):
        raise ValueError("Provide the approved AI provider hostnames.")
    env = os.environ.copy()
    env.update({
        "NOCODE_WEB_AUTH_USER": username.strip(),
        "NOCODE_WEB_AUTH_PASSWORD": password,
        "NOCODE_AI_ENABLED": "1",
        "NOCODE_AI_ALLOWED_HOSTS": hosts.strip(),
        "NOCODE_AI_TRUSTED_PROXY": "0",
    })
    # --quiet prevents resolved configuration (including credentials) being printed.
    subprocess.run(command + ["config", "--quiet"], env=env, check=True)
    # Same Compose project and DB volume. No down, volume deletion or key rotation.
    subprocess.run(command + ["build", "web", "server"], env=env, check=True)
    # Release the old web publication before the gateway takes over the same port.
    # Build first so a failed build does not interrupt the running installation.
    subprocess.run(command + ["stop", "web"], env=env, check=True)
    subprocess.run(command + ["up", "-d", "web", "server"], env=env, check=True)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--env-file", type=Path, required=True,
                        help="Existing NCS Docker .env file, containing current DB/encryption settings")
    args = parser.parse_args()
    try:
        deployment_command(args.env_file)
        print("Single-owner NCS login setup. Use an NCS password, not your AI API key.")
        username = input("NCS login name: ")
        password = getpass.getpass("NCS login password (at least 16 characters): ")
        if password != getpass.getpass("Repeat NCS login password: "):
            raise ValueError("Passwords do not match.")
        hosts = input("Approved provider hosts [api.openai.com,kiraai.vn]: ").strip()
        launch(args.env_file, username, password, hosts or "api.openai.com,kiraai.vn")
    except (ValueError, OSError) as exc:
        print(str(exc), file=sys.stderr)
        return 1
    except subprocess.CalledProcessError:
        print("Deployment failed. Resolve the Docker error above and retry. Web may be stopped if the gateway transition failed; no volumes were deleted.", file=sys.stderr)
        return 1
    except (KeyboardInterrupt, EOFError):
        print("Setup cancelled.", file=sys.stderr)
        return 1
    print("Containers started. Open your configured WEB_PORT (default http://localhost:3100) and sign in.")
    print("Then configure your provider in Settings > AI. Full Auto is not implemented.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
