from testlib import get_mock_port, load_test_args, mock_server_get_events, php_server_get, wait_until


def heartbeat():
    return next((e for e in mock_server_get_events() if e['type'] == 'heartbeat'), None)


def run_test():
    response = php_server_get(f'/?port={get_mock_port()}')
    if response.status_code == 204:
        return
    assert response.json() == {'model': 'test-model', 'usage': {'input_tokens': 10, 'output_tokens': 5}}
    assert wait_until(heartbeat, 90) is not None
    usage = heartbeat()['ai']
    assert usage == [{
        'provider': f'http://127.0.0.1:{get_mock_port()}',
        'model': 'test-model', 'calls': 2,
        'tokens': {'input': 20, 'output': 10, 'total': 30, 'cacheRead': 0, 'cacheWrite': 0},
    }], usage


if __name__ == '__main__':
    load_test_args()
    run_test()
