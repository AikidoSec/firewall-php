"""
Runs with AIKIDO_FEATURE_SSE enabled, so the agent listens for config updates on a stream
instead of only polling for them.

1. Checks that the route is open with the start config.
2. Checks that the agent connected to the config stream, which proves the feature flag reached
   the agent (the agent is spawned without an environment, so the flag travels over gRPC).
3. Changes the config and checks that the agent fetched it right away, instead of waiting for
   the config polling interval of 1 minute.
4. Checks that the updated policy blocks the route. Under PHP-FPM, parallel requests also
   verify that the same two workers allow the test user before the update and block it afterward.
"""

import time
from concurrent.futures import ThreadPoolExecutor

import requests
from testlib import *


CONFIG_PROPAGATION_TIMEOUT = 20


def read_worker():
    response = requests.get(f"http://localhost:{get_php_port()}/worker", timeout=5)
    return int(response.headers["X-Worker-Pid"]), response.status_code


def wait_for_workers(expected_status, workers=None):
    observed = {}
    deadline = time.monotonic() + CONFIG_PROPAGATION_TIMEOUT
    with ThreadPoolExecutor(max_workers=2) as pool:
        while time.monotonic() < deadline:
            probes = [pool.submit(read_worker) for _ in range(2)]
            observed.update(probe.result() for probe in probes)
            matching = {pid for pid, status in observed.items() if status == expected_status}
            if time.monotonic() <= deadline and len(matching) >= 2 and (workers is None or workers <= matching):
                return matching
    raise AssertionError(f"Expected HTTP {expected_status} on workers {workers or 'in both processes'}, got {observed}")


def run_test():
    response = php_server_get("/somethingVerySpecific")
    assert_response_code_is(response, 200)
    assert_response_body_contains(response, "Something")
    workers = wait_for_workers(200) if response.headers["X-PHP-SAPI"] == "fpm-fcgi" else None

    assert wait_until(lambda: mock_server_get_stream_connections() > 0, 30) is not None
    fetches = mock_server_get_config_fetch_count()
    started = time.monotonic()
    mock_server_set_config_file("change_config_allowed_ip.json")
    assert wait_until(lambda: mock_server_get_config_fetch_count() > fetches, 20) is not None

    if workers:
        wait_for_workers(403, workers)
        print(f"FPM workers {sorted(workers)} enforced the update after {time.monotonic() - started:.3f}s")

    url = f"http://localhost:{get_php_port()}/somethingVerySpecific"

    def route_is_blocked():
        response = requests.get(url, timeout=5)
        if response.status_code != 403:
            return False
        assert_response_header_contains(response, "Content-Type", "text")
        assert_response_body_contains(response, "is blocked due to: not allowed by config to access this endpoint!")
        return True

    assert wait_until(route_is_blocked, CONFIG_PROPAGATION_TIMEOUT) is not None, "PHP did not enforce the updated route policy"


if __name__ == "__main__":
    load_test_args()
    run_test()
