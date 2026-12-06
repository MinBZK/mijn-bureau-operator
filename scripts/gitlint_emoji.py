"""
Gitlint extra rules for the mijn-bureau-operator repository.

The title must be "<gitmoji>(<scope>) <subject>" and the commit must carry a
Developer Certificate of Origin sign-off.
"""

from __future__ import unicode_literals

import re
from typing import Any

import requests
from gitlint.rules import CommitMessageTitle, CommitRule, LineRule, RuleViolation

ALLOWED_SCOPES = [
    "operator",
    "api",
    "controller",
    "tenant",
    "charts",
    "ci",
    "docs",
    "deps",
    "tests",
    "policies",
    "settings",
    "other",
]


class GitmojiTitle(LineRule):
    """Validate "<gitmoji>(<scope>) <subject>"."""

    id = "UC1"
    name = "title-should-have-gitmoji-and-scope"
    target = CommitMessageTitle

    def validate(self, title: str, _commit: Any):
        gitmojis = requests.get(
            "https://raw.githubusercontent.com/carloscuesta/gitmoji/master/packages/gitmojis/src/gitmojis.json"
        ).json()["gitmojis"]
        emojis = [item["emoji"] for item in gitmojis]
        emoji_pattern = "|".join(emojis)
        scope_pattern = "|".join(ALLOWED_SCOPES)

        pattern = r"^({:s})\s?\(.*\)\s[a-zA-Z].*$".format(emoji_pattern)
        if not re.search(pattern, title):
            violation_msg = 'Title does not match "<gitmoji>(<scope>) <subject>"'
            deps_pattern = r"^({:s})\(deps\):\s[a-zA-Z].*$".format(emoji_pattern)
            if not re.search(deps_pattern, title):
                return [RuleViolation(self.id, violation_msg, title)]

        pattern = r"^({:s})\s?\({:s}\)\s[a-zA-Z].*$".format(emoji_pattern, scope_pattern)
        if not re.search(pattern, title):
            violation_msg = "The scope should be one of: {:s}".format(", ".join(ALLOWED_SCOPES))
            return [RuleViolation(self.id, violation_msg, title)]


class SignOff(CommitRule):
    """Require a Signed-off-by line in every commit."""

    id = "UC2"
    name = "commit-should-have-sign-off"

    def _message_to_text(self, message: Any) -> str:
        if isinstance(message, str):
            return message
        full = getattr(message, "full", None)
        if isinstance(full, str):
            return full
        title = getattr(message, "title", "")
        body = getattr(message, "body", "")
        title_text = title if isinstance(title, str) else str(title)
        body_text = body if isinstance(body, str) else str(body)
        combined = "\n\n".join(part for part in [title_text, body_text] if part)
        return combined if combined else str(message)

    def validate(self, commit: Any):
        message_text = self._message_to_text(commit.message)
        if not re.search(r"^Signed-off-by: (.+) <(.+)>$", message_text, re.MULTILINE):
            return [RuleViolation(self.id, "Commit message does not contain a sign-off line.", message_text)]
