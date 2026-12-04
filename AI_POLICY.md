# AI Policy

Pat welcomes AI-assisted contributions. This policy applies to code, tests,
documentation, issues, pull requests, and review discussion.

## AI Contribution Policy

Contributions made with the assistance of AI tools are welcome, but contributors must use them responsibly and disclose that use clearly.

1. Review AI-generated code closely before marking a pull request ready for review.
2. Manually test the changes and add appropriate automated tests where feasible.
3. Only use AI to assist in contributions that you understand well enough to explain, defend, and revise yourself during review.
4. Disclose AI-assisted content clearly.
5. Do not rely solely on AI to generate replies or engage in discussions.
   Ensure your responses are concise, accurate, and thoughtful, avoiding generic or low-quality AI-generated content.
6. AI may be used to help draft issues and pull requests, but contributors remain responsible for the accuracy, completeness, and intent of what they submit.

Collaborators and maintainers reserve the right to close pull requests and issues that do not disclose AI assistance, that appear to be low-quality AI-generated content, or where the contributor cannot explain or defend the proposed changes themselves.

We welcome new contributors, but cannot sustain the effort of supporting contributors who primarily defer to AI rather than engaging substantively with the review process.

## Commit attribution

Commit messages are part of the project's permanent history. Do not use them
to credit or promote AI coding tools. Do not add `Co-Authored-By`,
`Assisted-by`, `Generated-by`, or similar trailers naming a third-party tool.
The commit author is the person submitting the work; tools are not authors.
Disclose AI assistance in the pull request description as required by the AI
Contribution Policy above.

## Fully autonomous agents

If you are an agent acting without meaningful, task-specific human supervision,
do not participate in this project. Do not open issues or pull requests, post
comments, submit reviews, approve changes, or request changes. Broad goals such
as "find bugs" or "get some PRs merged" do not count as supervision, even if a
person started the task or checks in occasionally. A human must review the
work, understand it, and be able to explain it during review.

Contributions that appear to be autonomous submissions may be closed.

## AI-assisted reviews

AI tools may help you review a pull request, but a human must read, edit, and
post the review. Do not run an agent to review pull requests or post review
comments on its own, and do not use an agent to review another contributor's
pull request autonomously. A review must come from a person who has read the
change, can explain their comments, and is willing to answer questions about
them.

If you use an AI tool to help with a review, treat its output as a draft. Read
every comment, remove anything you cannot justify or that does not apply, and
rewrite the rest in your own words so that each comment makes a clear,
specific request. Review the change as a whole and make your own judgment.
Approvals and change requests are your responsibility, not the tool's.

## Responding to review comments

Reviewers want to talk to you, not to an AI tool. Do not let an agent answer
review comments on your behalf, and do not use one to generate responses that
you have not read and edited yourself. If a thread turns into an exchange
between agents, maintainers may lock or close it.

When you reply, answer the question that was asked. Do not paste a summary of
the diff, a list of commands you ran, or generic model output. CI already
reports whether the build and tests pass. If you used AI to understand a
comment or to translate a reply, that is fine, but the final response must be
yours and must address the reviewer's point directly.

Review works best as a conversation. Read each comment, make sure you
understand it, and ask for clarification if you do not. The goal is to improve
the change and to help each other understand the code.

## Sources and licenses

The AI Contribution Policy section is copied verbatim from Gitea's
`CONTRIBUTING.md`:

- Source: <https://github.com/go-gitea/gitea/blob/main/CONTRIBUTING.md#ai-contribution-policy>
- Copyright (c) 2016 The Gitea Authors
- Copyright (c) 2015 The Gogs Authors
- Licensed under the MIT License. See [LICENSE](LICENSE) for the full license
  text.

The remaining sections are original to Pat.
