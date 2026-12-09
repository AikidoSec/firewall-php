from pathlib import Path
from testlib import *


def run_test():
    worker = None
    checked_tokens = set()
    root = Path(__file__).resolve().parent
    for site in ['disabled', 'a', 'disabled', 'b', 'disabled', 'a', 'b', 'c', 'none', 'a']:
        document_root = root if site == 'none' else root / site
        for _ in range(10):
            response = php_server_get('/?path=../test_worker_config_switch/index.php',
                                      headers={'X-Test-Root': str(document_root)})
            assert_response_code_is(response, 200)
            result = response.json()
            if 'skip' in result:
                print(f"Skipping: {result['skip']}")
                return
            assert result['blocked'] == (site == 'b'), f'Site {site}: {result}'
            if worker is None or result['worker'] == worker:
                worker = result['worker']
                break
        else:
            raise AssertionError(f'Worker {worker} did not serve site {site} in 10 requests')
        print(f"Site {site}: {result}")
        if site == 'disabled' and 'b' not in checked_tokens:
            assert mock_server_get_token() != 'worker-site-b', 'Disabled site registered the shared token'
        elif site in ('a', 'b', 'c') and site not in checked_tokens:
            token = mock_server_get_token()
            assert token == f'worker-site-{site}', f'Site {site}: reporting token was {token}'
            checked_tokens.add(site)


if __name__ == '__main__':
    load_test_args()
    run_test()
