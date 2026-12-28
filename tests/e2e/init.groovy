// Disposable acceptance controller only. Launcher binds HTTP to loopback and
// uses a unique JENKINS_HOME. Never copy this to an existing installation.
import jenkins.model.Jenkins
def j = Jenkins.get()
def catalog = new File(j.rootDir, 'updates/fixture.json')
if (catalog.isFile()) {
    // Only the local locked artifact is offered. No public Update Center downloads.
    j.updateCenter.sites.replaceBy([new hudson.model.UpdateSite('fixture', new File(catalog.parentFile,'update-center.json').toURI().toString())])
}
if (System.getenv('JOPS_E2E_REQUIRE_PLUGINS') == 'true') {
    assert j.numExecutors == 0 : 'JCasC did not isolate Controller executors'
    def worker = j.getNode('jops-worker')
    assert worker != null : 'JCasC did not create the fixture worker'
    new File(j.rootDir, 'test-agent-secret').text = worker.toComputer().getJnlpMac()
} else {
    j.setNumExecutors(1)
}
jenkins.model.JenkinsLocationConfiguration.get().setUrl(System.getenv('JOPS_E2E_URL'))
j.setSlaveAgentPort(-1)
j.setSystemMessage('JOps for Jenkins isolated acceptance fixture')
def fixture = j.createProject(hudson.model.FreeStyleProject.class, 'jops-isolated-fixture')
if (System.getenv('JOPS_E2E_REQUIRE_PLUGINS') == 'true') {
    fixture.setAssignedLabel(j.getNode('jops-worker').getSelfLabel())
}
fixture.getBuildersList().add(new hudson.tasks.BatchFile('echo verified>evidence.txt'))
fixture.getPublishersList().add(new hudson.tasks.ArtifactArchiver('evidence.txt'))
fixture.save()
// Generated per-run test identity; never use a real user or a static fixture key.
def realm = new hudson.security.HudsonPrivateSecurityRealm(false)
def user = realm.createAccount('jops-test', java.util.UUID.randomUUID().toString())
j.setSecurityRealm(realm)
def authorization = new hudson.security.FullControlOnceLoggedInAuthorizationStrategy()
authorization.setAllowAnonymousRead(false)
j.setAuthorizationStrategy(authorization)
def token = user.getProperty(jenkins.security.ApiTokenProperty.class).tokenStore.generateNewToken('isolated-test')
new File(j.rootDir, 'test-api-token').text = token.plainValue
user.save()
j.save()
