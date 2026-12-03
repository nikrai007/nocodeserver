import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("start_ai", Path(__file__).with_name("start-ai.py"))
startup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(startup)


class StartupTests(unittest.TestCase):
    def test_existing_environment_and_safe_commands(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / ".env"
            original = "POSTGRES_DB=existing\nNOCODE_AI_ENABLED=0\n"
            path.write_text(original)
            with patch.object(startup.subprocess, "run") as run:
                startup.launch(path, "owner", "fake-password-16-chars", "kiraai.vn")
            self.assertEqual(run.call_count, 4)
            first, build, stop, second = run.call_args_list
            self.assertEqual(first.args[0][-2:], ["config", "--quiet"])
            self.assertEqual(build.args[0][-3:], ["build", "web", "server"])
            self.assertEqual(stop.args[0][-2:], ["stop", "web"])
            self.assertEqual(second.args[0][-4:], ["up", "-d", "web", "server"])
            self.assertNotIn("fake-password-16-chars", " ".join(second.args[0]))
            self.assertEqual(second.kwargs["env"]["NOCODE_AI_ENABLED"], "1")
            self.assertEqual(second.kwargs["env"]["NOCODE_WEB_AUTH_USER"], "owner")
            self.assertEqual(path.read_text(), original)

    def test_invalid_login_never_starts_docker(self):
        with tempfile.NamedTemporaryFile() as env:
            with patch.object(startup.subprocess, "run") as run:
                for user, password in [("", "long-password-12345"), ("owner", "short"), ("bad:name", "long-password-12345")]:
                    with self.assertRaises(ValueError):
                        startup.launch(Path(env.name), user, password, "kiraai.vn")
                run.assert_not_called()

    def test_invalid_compose_does_not_deploy(self):
        with tempfile.NamedTemporaryFile() as env:
            with patch.object(startup.subprocess, "run", side_effect=startup.subprocess.CalledProcessError(1, "docker")) as run:
                with self.assertRaises(startup.subprocess.CalledProcessError):
                    startup.launch(Path(env.name), "owner", "fake-password-16-chars", "kiraai.vn")
                self.assertEqual(run.call_count, 1)


if __name__ == "__main__":
    unittest.main()
