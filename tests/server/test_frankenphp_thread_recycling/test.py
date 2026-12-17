import os
import shutil
import socket
import subprocess

from testlib import get_mock_port, load_test_args, localhost_get_request, wait_for_reports


def run_test():
    if not shutil.which("frankenphp"):
        print("Skipping: requires FrankenPHP")
        return

    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    endpoint = f"http://127.0.0.1:{get_mock_port()}/"
    env = dict(
        os.environ,
        TEST_PORT=str(port),
        AIKIDO_TOKEN=f"AIK_TOKEN_TEST_{get_mock_port()}",
        AIKIDO_ENDPOINT=endpoint,
        AIKIDO_REALTIME_ENDPOINT=endpoint,
    )
    config = subprocess.run(
        ["frankenphp", "adapt", "--config", "Caddyfile"], env=env, capture_output=True, text=True
    )
    if config.returncode and "max_requests" in config.stderr:
        print("Skipping: this FrankenPHP version lacks max_requests")
        return
    assert config.returncode == 0, config.stderr

    server = subprocess.Popen(["frankenphp", "run", "--config", "Caddyfile"], env=env)
    try:
        response = localhost_get_request(port, "/hold")
        assert response.text == "okok", response.text
        heartbeat, = wait_for_reports(1, timeout=70)
        hits = {route["path"]: route["hits"] for route in heartbeat["routes"]}
        assert hits == {"/hold": 1, "/recycle": 1}, hits
    finally:
        server.terminate()
        server.wait(timeout=10)


if __name__ == "__main__":
    load_test_args()
    run_test()
