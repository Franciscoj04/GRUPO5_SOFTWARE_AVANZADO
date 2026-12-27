#!/usr/bin/env bash
# Crea el Multibranch Pipeline con sondeo cada minuto. Todo el flujo sigue estando en el Jenkinsfile.
source "$(dirname "$0")/lib.sh"
REPO="$(url_repo).git"
groovy <<G
def j = jenkins.model.Jenkins.get()
if (j.getItem('$JOB')) { println 'El job $JOB ya existe: no se modifica'; return }
def xml = '''<org.jenkinsci.plugins.workflow.multibranch.WorkflowMultiBranchProject>
  <triggers><com.cloudbees.hudson.plugins.folder.computed.PeriodicFolderTrigger><spec>* * * * *</spec><interval>60000</interval></com.cloudbees.hudson.plugins.folder.computed.PeriodicFolderTrigger></triggers>
  <sources class="jenkins.branch.MultiBranchProject\$BranchSourceList"><data><jenkins.branch.BranchSource>
    <source class="jenkins.plugins.git.GitSCMSource"><id>ticketera</id><remote>$REPO</remote><traits>
      <jenkins.plugins.git.traits.BranchDiscoveryTrait/>
      <jenkins.scm.impl.trait.RegexSCMHeadFilterTrait><regex>main|develop|demo/.*</regex></jenkins.scm.impl.trait.RegexSCMHeadFilterTrait>
    </traits></source>
  </jenkins.branch.BranchSource></data></sources>
  <factory class="org.jenkinsci.plugins.workflow.multibranch.WorkflowBranchProjectFactory"><scriptPath>Practica5/Jenkinsfile</scriptPath></factory>
</org.jenkinsci.plugins.workflow.multibranch.WorkflowMultiBranchProject>'''
j.createProjectFromXML('$JOB', new ByteArrayInputStream(xml.getBytes('UTF-8'))).scheduleBuild2(0)
println 'Job $JOB creado para $REPO; buscando ramas'
null
G
