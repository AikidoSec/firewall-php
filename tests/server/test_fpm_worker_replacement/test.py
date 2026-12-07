import time
from testlib import assert_response_code_is, load_test_args, mock_server_get_events, php_server_get, wait_for_events


def request_worker():
    response = php_server_get("/")
    assert_response_code_is(response, 200)
    return response.json()


def run_test():
    first = request_worker()
    if first["sapi"] != "fpm-fcgi":
        print("Skipping: requires PHP-FPM")
        return

    workers = {first["pid"], request_worker()["pid"]}
    assert len(workers) == 2, f"Expected two one-request FPM workers, got {workers}"
    started, = wait_for_events(1)
    assert started["type"] == "started"

    # The agent checks for dead servers every minute after two minutes of inactivity.
    time.sleep(185)

    replacements = {request_worker()["pid"], request_worker()["pid"]}
    assert len(replacements) == 2 and workers.isdisjoint(replacements), (workers, replacements)
    starts = [event for event in mock_server_get_events() if event["type"] == "started"]
    assert starts == [started], f"Expected one startup across worker replacement, got {len(starts)}"


if __name__ == "__main__":
    load_test_args()
    run_test()
