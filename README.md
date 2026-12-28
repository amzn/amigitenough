# Am I Git Enough?

AmIGitEnough is a tool that verifies that users have configured git for rebase workflows. The settings AmIGitEnough
recommends will help users minimize the number of unnecessary merge commits they create and the number of conflicts they
resolve. Experienced developers point new team members to AmIGitEnough because unnecessary merge commits in shared
branches are a shared burden.

# Usage

```bash
$ amigitenough
VALIDATION SUCCEEDED
```

# What Does AmIGitEnough Check For?

AmIGitEnough checks that the user has the following configurations. If validation fails, odds are the user does not have
these settings in their $HOME/.gitconfig or wherever else they have their configuration file located.

```
[rerere]  
	enabled = true  
[pull]  
	rebase = true
[commit]
	template = ~/.git-commit-template.txt
	cleanup = strip
```

Additionally, AmIGitEnough will verify that the user has configured their name and Email address.

# An Example

When the user does not have one of the required settings, AmIGitEnough will provide instructions to remedy the problem.

```bash
$ amigitenough
Rebase when performing "git pull" is not enabled. Correct this by running: git config --global pull.rebase true
VALIDATION FAILED
```

# Why rebase=true?

This setting ensures that `git pull` is actually performing `git pull --rebase`; pull operations rebase the user's local
changes on top of incoming commits fetched from the upstream branch.   
By default, `git pull` uses a *fetch* followed by a *merge*, and the merge will occasionally cause unnecessary
non-linear history even when the user is developing on the main branch.   
With this setting, `git pull` performs a *fetch* followed by a *rebase*.

# Why Enable Rerere?

The effect of `git pull --rebase` is that **all** missing changes starting from something called the `merge-base`
onwards get moved into your history from `upstream` before your changes. Sometimes there are conflicts to be resolved,
and this is expected. Conflicts will only need to be addressed once as long as the `merge-base` moves forward in time
after each `git pull --rebase`. When the `merge-base` gets "stuck" at a fixed point in history the user needs to resolve
the **same** conflicts after each execution of `git pull --rebase`.

A scenario where the `merge-base` could get "stuck"  is when the user pulls a change from a teammate's feature branch
into their own feature branch for the purpose of continuing development against the main branch using subsequent
rebases. Developers who work solo all the time are less likely to encounter this issue of a "stuck" `merge-base`.

We include the setting in `amigitenough` because the conflicts are bewildering when they occur, and we know of no
situation where having the setting is a disadvantage.

For more information about `rerere`, see this [book section](https://www.git-scm.com/book/en/v2/Git-Tools-Rerere).

# Why Git Templates and Conventional Commits?

A commit message template gives every commit the same shape. AmIGitEnough recommends a template that follows
[Conventional Commits](https://www.conventionalcommits.org), a small set of rules for commit messages that makes history
easy to read and lets tools generate changelogs and version numbers from it. A conventional commit message looks like this:

```
<type>[optional scope]: <description>

[optional body]

[optional footer(s)]
```

To set one up, save a template such as the following to `~/.git-commit-template.txt`:

```
# <type>[optional scope]: <description>
# Types: feat, fix, docs, style, refactor, test, chore, build, ci, perf
#
# [optional body]
#
# [optional footer(s)]
```

Then point git at it. `cleanup = strip` removes the commented guide lines from the final message.

```bash
git config --global commit.template ~/.git-commit-template.txt
git config --global commit.cleanup strip
```

AmIGitEnough checks that `commit.template` is set in your global configuration. It does not check the template's content.
For more on templates, see the `commit.template` entry in the [git-config documentation](https://git-scm.com/docs/git-config#Documentation/git-config.txt-committemplate).
