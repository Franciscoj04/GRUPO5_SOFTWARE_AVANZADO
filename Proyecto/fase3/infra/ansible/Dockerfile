# Entorno de Ansible: Windows no puede ser nodo de control. Incluye gcloud para entrar a las VMs por IAP.
FROM google/cloud-sdk:slim
RUN apt-get update && apt-get install -y --no-install-recommends python3-venv openssh-client \
 && python3 -m venv /opt/ansible && /opt/ansible/bin/pip install --no-cache-dir "ansible-core==2.19.*" \
 && rm -rf /var/lib/apt/lists/*
ENV PATH="/opt/ansible/bin:${PATH}" ANSIBLE_CONFIG=/ansible/ansible.cfg
WORKDIR /ansible
COPY entrada.sh /entrada.sh
ENTRYPOINT ["bash", "/entrada.sh"]
