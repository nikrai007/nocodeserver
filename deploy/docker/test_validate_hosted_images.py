"""Run with: python3 -m unittest discover -s deploy/docker -p test_validate_hosted_images.py"""

import copy
import unittest

from validate_hosted_images import validate


class ImageOnlyValidationTest(unittest.TestCase):
    def setUp(self):
        image = "registry.example/image@sha256:" + "a" * 64
        self.config = {
            "name": "ncs-hosted-images",
            "services": {
                name: {"image": image, "environment": {}}
                for name in ("edge", "web", "server", "ncs-db", "authenticator", "auth-db")
            },
        }
        services = self.config["services"]
        services["edge"]["volumes"] = [
            self.bind("/opt/hosted/nginx.template", "/etc/nginx/templates/default.conf.template"),
            self.bind("/secure/tls", "/etc/ncs-tls"),
        ]
        services["server"]["volumes"] = [self.bind("/secure/known_hosts", "/etc/ncs/known_hosts")]
        for name, keys in {
            "server": ("NOCODE_CREDENTIAL_ENCRYPTION_KEY", "POSTGRES_PASSWORD",
                       "NCS_SSH_ALLOW_CIDRS", "NCS_SSH_DENY_CIDRS", "NCS_SSH_ALLOWED_PORTS"),
            "authenticator": ("AUTH_SECRET", "DATABASE_URL", "SMTP_PASSWORD", "SMTP_USER"),
            "ncs-db": ("POSTGRES_PASSWORD",),
            "auth-db": ("POSTGRES_PASSWORD",),
        }.items():
            services[name]["environment"] = dict.fromkeys(keys, "test-only-value")

    @staticmethod
    def bind(source, target):
        return {"type": "bind", "source": source, "target": target, "read_only": True}

    def test_accepts_minimal_rendered_configuration(self):
        validate(self.config)

    def test_rejects_build_source_mount_ports_secret_and_unpinned_image(self):
        changes = (
            ("web", "build", {"context": "/source"}),
            ("web", "volumes", [self.bind("/source", "/app")]),
            ("server", "ports", [{"target": 8080, "published": "8080"}]),
            ("authenticator", "environment", {"AUTH_SECRET": "test-only-value"}),
            ("web", "image", "registry.example/image:latest"),
        )
        for service, key, value in changes:
            with self.subTest(service=service, key=key):
                config = copy.deepcopy(self.config)
                config["services"][service][key] = value
                with self.assertRaises(ValueError):
                    validate(config)

    def test_rejects_writable_or_relative_configuration_binds(self):
        for field, value in (("read_only", False), ("source", "relative/known_hosts")):
            with self.subTest(field=field):
                config = copy.deepcopy(self.config)
                config["services"]["server"]["volumes"][0][field] = value
                with self.assertRaises(ValueError):
                    validate(config)

    def test_requires_each_explicit_ssh_policy_setting(self):
        for key in ("NCS_SSH_ALLOW_CIDRS", "NCS_SSH_DENY_CIDRS", "NCS_SSH_ALLOWED_PORTS"):
            for value in (None, ""):
                with self.subTest(key=key, value=value):
                    config = copy.deepcopy(self.config)
                    config["services"]["server"]["environment"][key] = value
                    with self.assertRaises(ValueError):
                        validate(config)


if __name__ == "__main__":
    unittest.main()
