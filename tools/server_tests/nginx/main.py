import os
import subprocess
import re
import pwd
import psutil
import time
import glob
from pathlib import Path

nginx_global_conf = "/etc/nginx/nginx.conf"
if os.path.exists('/etc/alpine-release'):
    nginx_config_dir = "/etc/nginx/http.d"
else:
    nginx_config_dir = "/etc/nginx/conf.d"

php_fpm_bin = "/usr/sbin/php-fpm"
php_fpm_run_dir = "/run/php-fpm"
log_dir = "/var/log"

if os.path.exists('/etc/httpd'):
    # Centos
    php_fpm_config_dir = "/etc/php-fpm.d"
else:
    # Debian
    # Get the first PHP version from /etc/php
    php_versions = []
    if os.path.isdir('/etc/php'):
        php_versions = sorted([d for d in os.listdir('/etc/php') if os.path.isdir(os.path.join('/etc/php', d))])
    php_version = php_versions[0] if php_versions else "8.2"
    php_fpm_config_dir = f"/etc/php/{php_version}/fpm/pool.d"


def get_user_of_process(process_name):
    # Iterate over all running processes
    for proc in psutil.process_iter(['pid', 'name', 'username']):
        try:
            # Check if the process name matches
            if proc.info['name'] == process_name:
                print(f"Process '{process_name}' (PID: {proc.info['pid']}) is running under user: {proc.info['username']}")
        except (psutil.NoSuchProcess, psutil.AccessDenied, psutil.ZombieProcess):
            pass

nginx_conf_template = r"""
server {{
    listen {port};
    server_name {name};
    client_max_body_size 2m;

    root {test_dir};
    index index.php;

    location / {{
        try_files $uri $uri/ /index.php?$args;
    }}

    location ~ \.php$ {{
        fastcgi_split_path_info ^(.+\.php)(/.+)$;
        fastcgi_pass unix:{run_dir}/php-fpm-{name}.sock;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        fastcgi_index index.php;
        include fastcgi.conf;
    }}
}}
"""

php_fpm_conf_template = """[{name}]
user = {user}
group = {user}
listen = {run_dir}/php-fpm-{name}.sock
listen.owner = {user}
listen.group = {user}
listen.mode = 0660
pm = dynamic
pm.max_children = 5
pm.start_servers = 2
pm.min_spare_servers = 1
pm.max_spare_servers = 3
clear_env = no
catch_workers_output = yes
access.log = {log_dir}/php-fpm/access-{name}.log

php_admin_value[error_log] = {log_dir}/php-fpm/error-{name}.log
php_admin_flag[log_errors] = on

"""

def create_folder(folder_path):
    if not os.path.exists(folder_path):
        os.makedirs(folder_path)

def enable_config_line(file_path, line_to_check, comment_ch):
    # Read the nginx.conf file
    with open(file_path, 'r') as file:
        lines = file.readlines()

    # Prepare a regex pattern to match the commented line
    commented_line_pattern = r"\s*" + comment_ch + r"\s*" + re.escape(line_to_check.strip()) + r"\s*"

    # Initialize a flag to track changes
    changes_made = False

    # Iterate through the lines and check for the commented line
    with open(file_path, 'w') as file:
        for line in lines:
            if re.match(commented_line_pattern, line):
                # If the line is commented, uncomment it
                file.write(line.replace(comment_ch, "", 1).lstrip())
                changes_made = True
            else:
                # Otherwise, write the line as-is
                file.write(line)

    if changes_made:
        print(f"The line '{line_to_check}' was uncommented.")


def modify_nginx_conf(file_path):
    try:
        # Read the nginx configuration file
        with open(file_path, 'r') as file:
            content = file.read()

        # Replace 'user nginx;' or 'user www-data;' with 'user root;'
        content = content.replace('user nginx;', 'user root;')
        content = content.replace('user www-data;', 'user root;')

        # Write the modified content back to the file
        with open(file_path, 'w') as file:
            file.write(content)

        print(f"nginx.conf has been updated to use 'user root;'.")
    except FileNotFoundError:
        print(f"Error: File {file_path} not found.")
    except Exception as e:
        print(f"Error: {e}")

def nginx_create_conf_file(test_name, test_dir, server_port):
    nginx_config = nginx_conf_template.format(
        name = test_name,
        port = server_port,
        test_dir = test_dir,
        run_dir = php_fpm_run_dir
    )

    nginx_config_file = os.path.join(nginx_config_dir, f"{test_name}.conf")
    with open(nginx_config_file, "w") as fpm_file:
        fpm_file.write(nginx_config)

    print(f"Configured nginx config for {test_name}")


def select_nginx_user():
    users = pwd.getpwall()
    usernames = [user.pw_name for user in users]
    print("Users on system: ", usernames)
    nginx_user = "root"
    for u in ["nginx", "www-data"]:
        if u in usernames:
            nginx_user = u
            break
        
    print("Selected nginx user: ", nginx_user)


def php_fpm_create_conf_file(test_dir, test_name, user, env):
    php_fpm_config = php_fpm_conf_template.format(
        name = test_name,
        user = user,
        run_dir = php_fpm_run_dir,
        log_dir = log_dir
    )

    for e in env:
        php_fpm_config += f"env[%s] = %s\n" % (e, env[e])
        
    pool_settings = Path(test_dir) / "fpm-pool.conf"
    if pool_settings.is_file():
        php_fpm_config += pool_settings.read_text()

    php_fpm_config_file_path = os.path.join(php_fpm_config_dir, f"{test_name}.conf")
    with open(php_fpm_config_file_path, "w") as fpm_file:
        fpm_file.write(php_fpm_config)

    print(f"Configured PHP-FPM config for {test_name}")
    
    return php_fpm_config_file_path


def cleanup_glob(pattern):
    for f in glob.glob(pattern):
        try:
            if os.path.isdir(f):
                subprocess.run(['rm', '-rf', f], check=False)
            else:
                os.remove(f)
        except Exception as e:
            print(f"Failed to remove {f}: {e}")

def nginx_php_fpm_init(tests_dir):
    cleanup_glob(f'{php_fpm_config_dir}/*')


def nginx_php_fpm_process_test(test_data):
    enable_config_line(nginx_global_conf, f"include {nginx_config_dir}/*.conf;", '#')
    nginx_create_conf_file(test_data["test_name"], test_data["test_dir"], test_data["server_port"])

    test_data["fpm_config"] = php_fpm_create_conf_file(test_data["test_dir"], test_data["test_name"], "root", test_data["env"])
    return test_data


def wait_for_fpm_sockets(timeout=15):
    """Wait for all PHP-FPM pool sockets to be created."""
    expected_sockets = glob.glob(f'{php_fpm_config_dir}/*.conf')
    if not expected_sockets:
        return True
    
    start_time = time.time()
    while time.time() - start_time < timeout:
        existing_sockets = glob.glob(f'{php_fpm_run_dir}/php-fpm-*.sock')
        if len(existing_sockets) >= len(expected_sockets):
            print(f"All {len(existing_sockets)} PHP-FPM sockets are ready")
            return True
        time.sleep(0.5)
    
    existing_sockets = glob.glob(f'{php_fpm_run_dir}/php-fpm-*.sock')
    print(f"Warning: Only {len(existing_sockets)}/{len(expected_sockets)} PHP-FPM sockets ready after {timeout}s")
    return False

def nginx_php_fpm_pre_tests():
    subprocess.run(['pkill', 'nginx'], check=False)
    subprocess.run(['pkill', '-9', 'php-fpm'], check=False)
    time.sleep(2)
    
    cleanup_glob(f'{log_dir}/nginx/*')
    cleanup_glob(f'{log_dir}/php-fpm/*')
    cleanup_glob(f'{log_dir}/aikido-*/*')
    cleanup_glob(f'{php_fpm_run_dir}/*')
    for pid_file in ['/var/run/php-fpm.pid', '/run/php-fpm.pid']:
        try:
            os.remove(pid_file)
        except FileNotFoundError:
            pass
    
    create_folder(php_fpm_run_dir)
    create_folder(f'{log_dir}/php-fpm')
    modify_nginx_conf(nginx_global_conf)
    subprocess.run(['nginx'], check=True)
    subprocess.run([php_fpm_bin, '--allow-to-run-as-root'], check=True)
    print("nginx and php-fpm servers started, waiting for sockets...")
    wait_for_fpm_sockets()


def nginx_php_fpm_start_server(test_data, test_lib_dir, valgrind):
    return None


def nginx_php_fpm_uninit():
    subprocess.run(['pkill', 'nginx'], check=False)
    subprocess.run(['pkill', '-9', 'php-fpm'], check=False)
    time.sleep(1)
    cleanup_glob(f'{php_fpm_run_dir}/*')
