import importlib.util
import os
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('release', Path(__file__).parents[1] / 'codebuild_release.py')
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)

ENV = {'ECR_REPOSITORY_URL':'123456789012.dkr.ecr.eu-north-1.amazonaws.com/api', 'ECS_CLUSTER':'cluster', 'ECS_SERVICE':'api', 'GITHUB_BRANCH':'main', 'GITHUB_REPOSITORY_URL':'https://github.com/example/repo', 'CODEBUILD_RESOLVED_SOURCE_VERSION':'a'*40, 'CODEBUILD_BUILD_ID':'project:abc-123'}
OLD = {'desiredCount':1, 'runningCount':1, 'pendingCount':0, 'taskDefinition':'old', 'deployments':[{'taskDefinition':'old','status':'PRIMARY','rolloutState':'COMPLETED'}]}
NEW = {'desiredCount':1, 'runningCount':1, 'pendingCount':0, 'taskDefinition':'new', 'deployments':[{'taskDefinition':'new','status':'PRIMARY','rolloutState':'COMPLETED'}]}

class ReleaseTest(unittest.TestCase):
 def exercise(self, final):
  calls=[]
  def fake_aws(*args, input_data=None):
   calls.append(args)
   if args[:2] == ('ecr','describe-images'): return {'imageDetails':[{'imageDigest':'sha256:'+'1'*64}]}
   if args[:2] == ('ecs','describe-task-definition'): return {'taskDefinition':{'family':'api','runtimePlatform':{'cpuArchitecture':'ARM64'},'containerDefinitions':[{'name':'api','image':'old','environment':[{'name':'A','value':'B'}]}]}}
   if args[:2] == ('ecs','register-task-definition'):
    import json
    self.assertTrue(args[-1].startswith('file://')); req=json.loads(Path(args[-1][7:]).read_text()); self.assertEqual(req['containerDefinitions'][0]['environment'][0]['value'],'B'); self.assertTrue(req['containerDefinitions'][0]['image'].endswith('sha256:'+'1'*64))
    return {'taskDefinition':{'taskDefinitionArn':'new'}}
   return {}
  with patch.dict(os.environ,ENV,clear=True), patch.object(release,'check_head'), patch.object(release,'run',return_value='ignored'), patch.object(release,'service',side_effect=[OLD,OLD,OLD,final]), patch.object(release,'aws',side_effect=fake_aws):
   release.main()
  return calls
 def test_success(self):
  calls=self.exercise(NEW)
  self.assertEqual(sum(c[:2]==('ecs','update-service') for c in calls),1)
 def test_circuit_breaker_rollback_is_failure(self):
  with self.assertRaisesRegex(RuntimeError,'rolled back'):
   self.exercise(OLD)
 def test_reject_stale_commit(self):
  with patch.dict(os.environ,ENV,clear=True), patch.object(release,'run',return_value='b'*40+'\trefs/heads/main'):
   with self.assertRaisesRegex(RuntimeError,'no longer'):
    release.check_head()

if __name__ == '__main__': unittest.main()
