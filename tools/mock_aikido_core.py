from flask import Flask, request, jsonify, Response
import sys
import os
import json
import time
import gzip

app = Flask(__name__)

responses = {
    "config": {},
    "configUpdatedAt": {},
    "lists": {}
}

events = []
server_down = False
php_version = ""
platform_name = ""

stream_events = []
last_config_updated_at = 0

# Counters used by tests to check how the agent got a config update
config_fetch_count = 0
stream_connection_count = 0

excluded_routes = ['mock_get_events', 'mock_tests_simple', 'mock_down', 'mock_up',
                   'mock_get_config_fetch_count', 'mock_get_stream_connections']

def load_config(j):
    global last_config_updated_at
    # The agent ignores a config that is not newer than the one it has, so two configs
    # loaded within the same second must still get increasing timestamps.
    configUpdatedAt = max(int(time.time()), last_config_updated_at + 1)
    last_config_updated_at = configUpdatedAt
    responses["listsByToken"] = j.pop("listsByToken", {})
    responses["lists"] = { "success": True, "serviceId": j["serviceId"] }
    if "blockedIPAddresses" in j:
        responses["lists"]["blockedIPAddresses"] = j["blockedIPAddresses"]
        del j["blockedIPAddresses"]
    if "monitoredIPAddresses" in j:
        responses["lists"]["monitoredIPAddresses"] = j["monitoredIPAddresses"]
        del j["monitoredIPAddresses"]
    if "monitoredUserAgents" in j:
        responses["lists"]["monitoredUserAgents"] = j["monitoredUserAgents"]
        del j["monitoredUserAgents"]
    if "blockedUserAgents" in j:
        responses["lists"]["blockedUserAgents"] = j["blockedUserAgents"]
        del j["blockedUserAgents"]
    if "lists_allowedIPAddresses" in j:
        responses["lists"]["allowedIPAddresses"] = j["lists_allowedIPAddresses"]
        del j["lists_allowedIPAddresses"]
    if "userAgentDetails" in j:
        responses["lists"]["userAgentDetails"] = j["userAgentDetails"]
        del j["userAgentDetails"]
    if "sidequest" in j:
        responses["sidequest"] = j.pop("sidequest")
    responses["config"] = j
    responses["config"]["configUpdatedAt"] = configUpdatedAt
    responses["configUpdatedAt"] = { "serviceId": 1, "configUpdatedAt": configUpdatedAt }
    stream_events.append(("config-updated", responses["configUpdatedAt"]))
    print(f"Loaded new runtime config!")

def gzip_response(data):
    json_str = json.dumps(data)
    gzipped = gzip.compress(json_str.encode('utf-8'))
    response = Response(gzipped)
    response.headers['Content-Encoding'] = 'gzip'
    response.headers['Content-Type'] = 'application/json'
    return response

token = None

@app.before_request
def check_server_status():
    global server_down
    if request.endpoint in excluded_routes:
        return None
    if request.headers.get('Authorization') is not None:
        global token
        token = request.headers.get('Authorization')
        print("Token: ", token)
    if server_down:
        return gzip_response({"error": "Service Unavailable"}), 503

@app.route('/config', methods=['GET'])
def get_config():
    return gzip_response(responses["configUpdatedAt"])

@app.route('/api/runtime/config', methods=['GET'])
def get_runtime_config():
    global config_fetch_count
    config_fetch_count += 1
    return gzip_response(responses["config"])

@app.route('/api/runtime/firewall/lists', methods=['GET'])
def get_lists_config():
    accept_encoding = request.headers.get('Accept-Encoding', '').lower()
    if 'gzip' not in accept_encoding:
        return jsonify({
            "success": False,
            "error": "Accept-Encoding header must include 'gzip' for firewall lists endpoint"
        }), 400

    overrides = responses.get("listsByToken", {}).get(request.headers.get("Authorization"), {})
    return gzip_response({**responses["lists"], **overrides})

@app.route('/api/runtime/stream', methods=['GET'])
def get_runtime_stream():
    if 'text/event-stream' not in request.headers.get('Accept', ''):
        return jsonify({
            "success": False,
            "error": "Accept header must include 'text/event-stream' for the config stream endpoint"
        }), 400

    global stream_connection_count
    stream_connection_count += 1

    def event_stream(next_event):
        # Lines starting with a colon are comments, which clients use to detect a live connection
        yield ": connected\n\n"
        seconds_since_keep_alive = 0
        while True:
            while next_event < len(stream_events):
                name, data = stream_events[next_event]
                next_event += 1
                yield f"event: {name}\ndata: {json.dumps(data)}\n\n"
            time.sleep(0.2)
            seconds_since_keep_alive += 0.2
            if seconds_since_keep_alive >= 15:
                seconds_since_keep_alive = 0
                yield ": keep-alive\n\n"

    response = Response(event_stream(len(stream_events)), mimetype='text/event-stream')
    response.headers['Cache-Control'] = 'no-cache'
    response.headers['X-Accel-Buffering'] = 'no'
    return response

@app.route('/api/runtime/events', methods=['POST'])
def post_events():
    print("Got event: ", request.get_json())
    if request.get_json():
        e = request.get_json()
        global php_version
        global platform_name
        if e["type"] == "started" and php_version == "":
            php_version = e["agent"]["platform"]["version"]
            print("PHP version: ", php_version)
        if e["type"] == "started" and platform_name == "":
            platform_name = e["agent"]["platform"]["name"]
            print("Platform name: ", platform_name)
        events.append(e)
        if e["type"] == "custom":
            return gzip_response({"success": True})
    return gzip_response(responses["config"])

@app.route('/mock/config', methods=['POST'])
def mock_set_config():
    load_config(request.get_json())
    return gzip_response({})

@app.route('/mock/push_config_updated', methods=['POST'])
def mock_push_config_updated():
    stream_events.append(("config-updated", responses["configUpdatedAt"]))
    return gzip_response({})

@app.route('/api/runtime/sidequest/config', methods=['GET'])
def get_sidequest_config():
    if "sidequest" not in responses:
        return "", 204
    return gzip_response(responses["sidequest"])

@app.route('/mock/sidequest_ips', methods=['POST'])
def mock_update_sidequest_ips():
    change = request.get_json()
    current = responses["sidequest"]
    ips = set(current["sidequestIPs"]).difference(change["removed"]).union(change["added"])
    responses["sidequest"] = {**current, "updatedAt": change["updatedAt"], "sidequestIPs": sorted(ips)}
    stream_events.append(("sidequest-ips-changed", change))
    return gzip_response({})

@app.route('/mock/down', methods=['POST'])
def mock_down():
    global server_down
    server_down = True
    return gzip_response({})

@app.route('/mock/up', methods=['POST'])
def mock_up():
    global server_down
    server_down = False
    return gzip_response({})

@app.route('/mock/events', methods=['GET'])
def mock_get_events():
    return gzip_response(events)

@app.route('/mock/config_fetch_count', methods=['GET'])
def mock_get_config_fetch_count():
    return gzip_response({"config_fetch_count": config_fetch_count})

@app.route('/mock/stream_connections', methods=['GET'])
def mock_get_stream_connections():
    return gzip_response({"stream_connections": stream_connection_count})

@app.route('/tests/v1/responses', methods=['POST'])
def mock_ai_response():
    return jsonify(model="test-model", usage={"input_tokens": 10, "output_tokens": 5})

@app.route('/tests/simple', methods=['GET'])
def mock_tests_simple():
    time.sleep(1)
    return gzip_response("{}")

@app.route('/mock/php_version', methods=['GET'])
def mock_get_php_version():
    return gzip_response({"php_version": php_version})

@app.route('/mock/platform_name', methods=['GET'])
def mock_get_platform_name():
    return gzip_response({"platform_name": platform_name})

@app.route('/mock/token', methods=['GET'])
def mock_get_token():
    return gzip_response({"token": token})

if __name__ == '__main__':
    if len(sys.argv) < 2 or len(sys.argv) > 3:
        print("Usage: python mock_aikido_core.py <port> [config_file]")
        sys.exit(1)
    
    port = int(sys.argv[1])
    
    if len(sys.argv) == 3:
        config_file = sys.argv[2]
        if os.path.exists(config_file):
            try:
                with open(config_file, 'r') as file:
                    load_config(json.load(file))
            except json.JSONDecodeError:
                print(f"Error: Could not decode JSON from {config_file}")
                sys.exit(1)
        else:
            print(f"Error: File {config_file} not found")
            sys.exit(1)
    
    app.run(host='127.0.0.1', port=port)
