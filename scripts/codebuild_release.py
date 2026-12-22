#!/usr/bin/env python3
"""Publish one immutable image and roll the existing ECS service; no migrations."""
import json
import os
import re
import subprocess
import sys
import tempfile
import time


def run(*args, input_text=None):
    return subprocess.run(args, input=input_text, text=True, check=True, stdout=subprocess.PIPE).stdout.strip()


def aws(*args, input_data=None):
    return json.loads(run('aws', *args, '--output', 'json', '--no-cli-pager', input_text=input_data))


def check_head():

    os.environ['GIT_TERMINAL_PROMPT'] = '0'
    result = run('git', 'ls-remote', '--exit-code', os.environ['GITHUB_REPOSITORY_URL'], 'refs/heads/' + os.environ['GITHUB_BRANCH'])
    head = result.split()[0]
    if head != os.environ['CODEBUILD_RESOLVED_SOURCE_VERSION']:
        raise RuntimeError('Build commit is no longer the configured branch head; refusing deployment')


def service():
    response = aws('ecs', 'describe-services', '--cluster', os.environ['ECS_CLUSTER'], '--services', os.environ['ECS_SERVICE'])
    if response.get('failures') or len(response['services']) != 1:
        raise RuntimeError('ECS service not found')
    return response['services'][0]


def main():
    check_head()
    current = service()
    if current['desiredCount'] < 1 or len(current['deployments']) != 1 or current['deployments'][0].get('rolloutState') != 'COMPLETED':
        raise RuntimeError('Service must be running and stable before releasing')
    old = current['taskDefinition']
    repository = os.environ['ECR_REPOSITORY_URL']
    registry, name = repository.split('/', 1)
    source = os.environ['CODEBUILD_RESOLVED_SOURCE_VERSION']
    if not re.fullmatch(r'[0-9a-f]{40}', source):
        raise RuntimeError('Expected full Git commit SHA')
    unique = os.environ['CODEBUILD_BUILD_ID'].split(':')[-1]
    if not re.fullmatch(r'[A-Za-z0-9-]+', unique):
        raise RuntimeError('Invalid build identifier')
    tag = f'{source[:12]}-{unique}'
    image = f'{repository}:{tag}'
    run('docker', 'build', '--platform', 'linux/arm64', '-t', image, 'backend')
    password = run('aws', 'ecr', 'get-login-password')
    run('docker', 'login', '--username', 'AWS', '--password-stdin', registry, input_text=password)
    run('docker', 'push', image)
    result = aws('ecr', 'describe-images', '--repository-name', name, '--image-ids', 'imageTag=' + tag)
    digest = result['imageDetails'][0]['imageDigest']
    if not re.fullmatch(r'sha256:[a-f0-9]{64}', digest):
        raise RuntimeError('Invalid ECR digest')
    definition = aws('ecs', 'describe-task-definition', '--task-definition', old)['taskDefinition']
    keys = ('family', 'taskRoleArn', 'executionRoleArn', 'networkMode', 'containerDefinitions', 'volumes', 'placementConstraints', 'requiresCompatibilities', 'cpu', 'memory', 'pidMode', 'ipcMode', 'proxyConfiguration', 'inferenceAccelerators', 'ephemeralStorage', 'runtimePlatform')
    request = {k: definition[k] for k in keys if k in definition}
    matches = [c for c in request['containerDefinitions'] if c['name'] == 'api']
    if len(matches) != 1 or request.get('runtimePlatform', {}).get('cpuArchitecture') != 'ARM64':
        raise RuntimeError('Unexpected task definition; refusing deployment')
    matches[0]['image'] = f'{repository}@{digest}'
    check_head()
    if service()['taskDefinition'] != old:
        raise RuntimeError('Service revision changed during build; refusing deployment')
    with tempfile.NamedTemporaryFile(mode='w', encoding='utf-8') as task_file:
        json.dump(request, task_file)
        task_file.flush()
        new = aws('ecs', 'register-task-definition', '--cli-input-json', 'file://' + task_file.name)['taskDefinition']['taskDefinitionArn']
    check_head()
    if service()['taskDefinition'] != old:
        raise RuntimeError('Service revision changed before update; refusing deployment')
    aws('ecs', 'update-service', '--cluster', os.environ['ECS_CLUSTER'], '--service', os.environ['ECS_SERVICE'], '--task-definition', new)
    print(f'Deploying {new} image {digest}; previous revision {old}', flush=True)
    deadline = time.monotonic() + 1800
    while time.monotonic() < deadline:
        state = service()
        deployments = state['deployments']
        target = next((d for d in deployments if d['taskDefinition'] == new), None)
        primary = next((d for d in deployments if d['status'] == 'PRIMARY'), None)
        if target and target.get('rolloutState') == 'FAILED':
            raise RuntimeError('ECS deployment failed: ' + target.get('rolloutStateReason', 'unknown'))
        if not primary or primary['taskDefinition'] != new:
            raise RuntimeError('Deployment replaced or circuit-breaker rolled back')
        if len(deployments) == 1 and primary.get('rolloutState') == 'COMPLETED' and state['taskDefinition'] == new and state['runningCount'] == state['desiredCount'] and state['pendingCount'] == 0:
            print('Deployment completed and target revision verified', flush=True)
            return
        time.sleep(15)
    raise RuntimeError('Deployment did not stabilize within 30 minutes')


if __name__ == '__main__':
    try:
        main()
    except (RuntimeError, subprocess.CalledProcessError, KeyError, ValueError) as exc:
        print(f'Release failed: {exc}', file=sys.stderr)
        sys.exit(1)
