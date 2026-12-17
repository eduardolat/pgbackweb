#!/bin/bash

# Create the root's .bashrc
cat << 'EOF' >> /root/.bashrc

# Define command aliases
alias ll='ls -alh'
alias c='clear'
alias t='task'

# Set the user file-creation mode mask to 000
umask 000

# Load bash-completion in interactive shells only
if [[ $- == *i* ]] && [ -f /usr/share/bash-completion/bash_completion ]; then
  . /usr/share/bash-completion/bash_completion
fi

# Enable Task shell completions
eval "$(task --completion bash)"
complete -o default -F _task t

EOF

# Configure file permissions for the /workspaces directory
chmod -R 777 /workspaces

# Configure git
git config core.fileMode false

# Install development dependencies
task deps
