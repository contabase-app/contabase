#!/usr/bin/env bash
set -euo pipefail

# Fail-closed guard for public GitHub workflows.
#
# Gitea reads both .gitea/workflows and .github/workflows by default
# ([actions].WORKFLOW_DIRS). Private staging repositories share the same
# workflow files, so every job in .github/workflows must be constrained to
# GitHub.com AND to the public repository identity. A server-url-only guard is
# insufficient when a private staging copy lives on GitHub with the same name.
#
# The accepted expression is a pure conjunction containing:
#   github.server_url == 'https://github.com'
#   github.repository == 'contabase-app/contabase'
# Any "||" or "!" is rejected: it could make the guard satisfiable on a
# private staging repository.

root="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
workflow_dir="$root/.github/workflows"

if [[ ! -d "$workflow_dir" ]]; then
  echo "ERROR: workflow directory not found: $workflow_dir" >&2
  exit 2
fi

if ! command -v ruby >/dev/null 2>&1; then
  echo "ERROR: ruby is required to parse workflow YAML" >&2
  exit 2
fi

ruby - "$workflow_dir" <<'RUBY'
require 'yaml'

dir = ARGV.fetch(0)
required_server = "github.server_url == 'https://github.com'"
required_repository = "github.repository == 'contabase-app/contabase'"

files = Dir.glob(File.join(dir, '*.{yml,yaml}')).sort
if files.empty?
  warn "ERROR: no workflow files found in #{dir}"
  exit 2
end

safe_options = { permitted_classes: [], permitted_symbols: [], aliases: true }
problems = []

files.each do |path|
  begin
    raw = File.read(path)
    doc =
      if Psych.method(:safe_load).parameters.any? { |kind, _name| kind == :key }
        Psych.safe_load(raw, **safe_options)
      else
        Psych.safe_load(raw, [], [], true)
      end
  rescue StandardError => error
    problems << "#{File.basename(path)}: yaml-parse-error: #{error.class}: #{error.message}"
    next
  end

  unless doc.is_a?(Hash)
    problems << "#{File.basename(path)}: workflow is not a mapping"
    next
  end

  jobs = doc['jobs']
  unless jobs.is_a?(Hash) && !jobs.empty?
    problems << "#{File.basename(path)}: workflow has no jobs"
    next
  end

  jobs.each do |job_id, job|
    unless job.is_a?(Hash)
      problems << "#{File.basename(path)}##{job_id}: job is not a mapping"
      next
    end

    condition = job['if']
    unless condition.is_a?(String)
      problems << "#{File.basename(path)}##{job_id}: missing job-level platform guard"
      next
    end

    normalized = condition.gsub(/\s+/, ' ').strip
    if normalized.include?('||')
      problems << "#{File.basename(path)}##{job_id}: guard uses '||'"
    end
    if normalized.include?('!')
      problems << "#{File.basename(path)}##{job_id}: guard uses '!'"
    end
    unless normalized.include?(required_server)
      problems << "#{File.basename(path)}##{job_id}: guard lacks #{required_server}"
    end
    unless normalized.include?(required_repository)
      problems << "#{File.basename(path)}##{job_id}: guard lacks #{required_repository}"
    end
  end
end

if problems.empty?
  puts 'workflow platform guards: PASS'
  exit 0
end

warn 'workflow platform guards: FAIL'
problems.each { |problem| warn "  #{problem}" }
exit 1
RUBY
