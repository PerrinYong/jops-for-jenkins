// Disposable acceptance controller only. Launcher binds HTTP to loopback and
// uses a unique JENKINS_HOME. Never copy this to an existing installation.
import jenkins.model.Jenkins
def j = Jenkins.get()
if (System.getenv('JOPS_E2E_REQUIRE_PLUGINS') == 'true') {
    assert j.numExecutors == 0 : 'JCasC did not isolate Controller executors'
    def worker = j.getNode('harness-worker')
    assert worker != null : 'JCasC did not create the fixture worker'
    new File(j.rootDir, 'test-agent-secret').text = worker.toComputer().getJnlpMac()
} else {
    j.setNumExecutors(1)
}
j.setSlaveAgentPort(-1)
j.setSystemMessage('Jenkins Harness isolated acceptance fixture')
j.createProject(hudson.model.FreeStyleProject.class, 'harness-isolated-fixture')
// Generated per-run test identity; never use a real user or a static fixture key.
def realm = new hudson.security.HudsonPrivateSecurityRealm(false)
def user = realm.createAccount('harness-test', java.util.UUID.randomUUID().toString())
j.setSecurityRealm(realm)
def authorization = new hudson.security.FullControlOnceLoggedInAuthorizationStrategy()
authorization.setAllowAnonymousRead(false)
j.setAuthorizationStrategy(authorization)
def token = user.getProperty(jenkins.security.ApiTokenProperty.class).tokenStore.generateNewToken('isolated-test')
new File(j.rootDir, 'test-api-token').text = token.plainValue
user.save()
j.save()
