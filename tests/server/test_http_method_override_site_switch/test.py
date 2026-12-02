import json
from pathlib import Path
from tempfile import TemporaryDirectory
from testlib import *


def run_test():
    with TemporaryDirectory(dir=Path(__file__).resolve().parent) as fixture:
        root = Path(fixture)
        root.chmod(0o755)
        for site in ['plain-a', 'symfony', 'plain-b']:
            public = root / site / 'public'
            public.mkdir(parents=True)
            packages = [{'name': 'symfony/http-foundation', 'version': 'v7.3.6'}] if site == 'symfony' else []
            (public.parent / 'composer.lock').write_text(json.dumps({'packages': packages}))

        response = php_server_get('/', headers={'X-Test-Root': str(root / 'plain-a' / 'public')})
        assert_response_code_is(response, 200)
        if 'skip' in response.json():
            print(f"Skipping: {response.json()['skip']}")
            return

        workers = {}
        for site in ['plain-a', 'symfony', 'plain-b'] * 4:
            headers = {'X-Test-Root': str(root / site / 'public'), 'X-HTTP-Method-Override': 'PATCH'}
            response = php_server_post('/', {}, headers=headers)
            assert_response_code_is(response, 200)
            result = response.json()
            assert result['whitelisted'] == (site == 'symfony'), f'Site {site}: {result}'
            worker = result['worker']
            workers.setdefault(worker, set()).add(site == 'symfony')

        assert any(len(sites) == 2 for sites in workers.values()), f'No worker switched between frameworks: {workers}'


if __name__ == '__main__':
    load_test_args()
    run_test()
