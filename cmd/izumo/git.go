package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

func gitCmd(dir string, args ...string) *exec.Cmd {
	return exec.Command("git", append([]string{"-C", dir}, args...)...)
}

// gitOut: trimmed stdout, stderr dropped
func gitOut(dir string, args ...string) (string, error) {
	out, err := gitCmd(dir, args...).Output()
	return strings.TrimSpace(string(out)), err
}

// gitOK: did it succeed, output dropped
func gitOK(dir string, args ...string) bool { return gitCmd(dir, args...).Run() == nil }

// gitRun: stderr shown, as git's own messages explain failures best
func gitRun(dir string, args ...string) error {
	c := gitCmd(dir, args...)
	c.Stderr = os.Stderr
	return c.Run()
}

func isAncestor(dir, a, b string) bool { return gitOK(dir, "merge-base", "--is-ancestor", a, b) }

func hasRef(dir, ref string) bool { return gitOK(dir, "show-ref", "--verify", "--quiet", ref) }

// origin as a clone last fetched it: its branches and default branch, read once per clone and
// read again after a fetch
type origin struct {
	branches map[string]bool
	head     string // origin/<default branch>, empty when origin/HEAD is unknown
}

var origins sync.Map // clone -> *origin

func originOf(clone string) *origin {
	if o, ok := origins.Load(clone); ok {
		return o.(*origin)
	}
	o := &origin{branches: map[string]bool{}}
	refs, _ := gitOut(clone, "for-each-ref", "--format=%(refname:lstrip=3)", "refs/remotes/origin/")
	for _, b := range strings.Split(refs, "\n") {
		if b != "" && b != "HEAD" {
			o.branches[b] = true
		}
	}
	o.head, _ = gitOut(clone, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	actual, _ := origins.LoadOrStore(clone, o)
	return actual.(*origin)
}

type fetchOnce struct {
	sync.Once
	ok bool
}

var fetches sync.Map // clone -> *fetchOnce: one fetch per clone and run is enough

// fetch prunes: a remote branch deleted on GitHub must stop counting as "pushed"
func fetch(clone string) bool {
	v, _ := fetches.LoadOrStore(clone, &fetchOnce{})
	f := v.(*fetchOnce)
	f.Do(func() {
		f.ok = gitOK(clone, "fetch", "--quiet", "--prune", "origin")
		origins.Delete(clone)
		if !f.ok {
			say("%s: fetch failed, using local refs", path.Base(clone))
		}
	})
	return f.ok
}

// fetchAll fetches the root's clones of these repos in parallel
func fetchAll(repos []string) {
	var n atomic.Int32
	defer gather("fetching", &n, len(repos))()
	parallel(len(repos), func(i int) bool { defer n.Add(1); return fetch(path.Join(root, repos[i])) })
}

// baseRef: origin/<branch> work starts from: task base, else the repo's in BASES, else BASE,
// else origin's default branch.
// A repo without that branch on origin (mixed roots) falls back to its default branch.
func baseRef(clone, b string) (string, error) {
	if b == "" {
		b = cmp.Or(cfgBases[path.Base(clone)], cfgBase)
	}
	o := originOf(clone)
	if b != "" && o.branches[b] {
		return "origin/" + b, nil
	}
	if o.head != "" {
		return o.head, nil
	}
	return "", fmt.Errorf("%s: origin/HEAD unknown; set BASE in .izumo or run: git -C '%s' remote set-head origin -a", path.Base(clone), clone)
}

func prodRef(clone, b string) (string, error) {
	if p := cmp.Or(cfgProds[path.Base(clone)], cfgProd); p != "" && originOf(clone).branches[p] {
		return "origin/" + p, nil
	}
	return baseRef(clone, b)
}

// onOrigin: is origin/<branch> there, fetching once if not?
func onOrigin(clone, b string) bool {
	return originOf(clone).branches[b] || fetch(clone) && originOf(clone).branches[b]
}

// checkBase: a base asked for by name must be on origin in at least one repo; otherwise it is
// a typo or an unpushed branch, and the default branch would stand in silently
func checkBase(b string, repos []string) error {
	clones := 0
	for _, r := range repos {
		if !isDir(path.Join(root, r, ".git")) {
			continue
		}
		clones++
		if onOrigin(path.Join(root, r), b) {
			return nil
		}
	}
	if clones > 0 {
		return fmt.Errorf("no repo has origin/%s; push it first, or check the name", b)
	}
	return nil
}

// stage: how far a repo's work went
type stage string

const (
	stageEmpty    stage = "empty"  // no commits yet
	stageWip      stage = "wip"    // commits only here
	stagePushed   stage = "pushed" // every commit pushed, no PR yet
	stagePR       stage = "pr"     // open PR
	stageBase     stage = "base"   // merged, not shipped
	stageProd     stage = "prod"
	stageDetached stage = "detached"
	stageRef      stage = "ref"   // only read: detached on the base, never ships
	stageError    stage = "error" // couldn't tell
)

type repoState struct {
	branch, head                  string
	stage                         stage
	modified, untracked, unpushed int
	behind                        int   // a reference: commits its base got since; izumo pull catches up
	noPR                          int64 // pushed and gh knows no PR for it: the last commit's time
	pr, review, ci                string
	conflict                      bool // open PR that can't merge into its base
}

func (s repoState) dirty() bool { return s.modified+s.untracked > 0 }

func stateOf(t task, repo string) (s repoState, err error) {
	wt, src := path.Join(tasksDir, t.name, repo), path.Join(root, repo)
	// one call for branch, commit and changes
	status, err := gitCmd(wt, "status", "--porcelain=v2", "--branch").Output()
	if err != nil {
		return s, fmt.Errorf("%s: git status failed", repo)
	}
	for _, l := range strings.Split(string(status), "\n") {
		switch {
		case strings.HasPrefix(l, "# branch.oid "):
			s.head = strings.TrimPrefix(l, "# branch.oid ")
		case strings.HasPrefix(l, "# branch.head "):
			if b := strings.TrimPrefix(l, "# branch.head "); b != "(detached)" {
				s.branch = b
			}
		case strings.HasPrefix(l, "? "):
			s.untracked++
		case l != "" && l[0] != '#' && l[0] != '!':
			s.modified++
		}
	}
	// a commit in prod stays there: what proved it once, the slowest part of ls, need not run again
	if s.branch != "" && !t.isRef(repo) && wasShipped(t.name, repo, s.head) {
		s.stage = stageProd
		return s, nil
	}
	defer func() {
		if err == nil && s.stage == stageProd {
			markShipped(t.name, repo, s.head)
		}
	}()
	n, _ := gitOut(wt, "rev-list", "--count", "HEAD", "--not", "--remotes")
	s.unpushed, _ = strconv.Atoi(n)
	if t.isRef(repo) {
		s.stage = stageRef
		if base, err := baseRef(src, t.base); err == nil {
			n, _ := gitOut(wt, "rev-list", "--count", "HEAD.."+base)
			s.behind, _ = strconv.Atoi(n)
		}
		return s, nil
	}
	if s.branch == "" {
		s.stage = stageDetached
		return s, nil
	}
	// oldest reflog entry = where the branch started; still there means no work on it
	reflog, _ := gitOut(wt, "log", "-g", "--format=%H %ct", "refs/heads/"+s.branch)
	created, _, _ := strings.Cut(reflog[strings.LastIndex(reflog, "\n")+1:], " ")
	_, last, _ := strings.Cut(reflog[:strings.IndexByte(reflog+"\n", '\n')], " ") // newest entry: HEAD
	baseR, err := baseRef(src, t.base)
	if err != nil {
		return s, err
	}
	prodR, err := prodRef(src, t.base)
	if err != nil {
		return s, err
	}
	switch {
	case s.head == created:
		s.stage = stageEmpty
	case isAncestor(wt, s.head, prodR):
		s.stage = stageProd
	case isAncestor(wt, s.head, baseR):
		s.stage = stageBase
	default:
		s.stage = stageWip
	}
	if s.stage == stageEmpty || s.stage == stageProd {
		return s, nil
	}
	if s.stage == stageWip && s.unpushed == 0 {
		s.stage = stagePushed
	}
	p, asked := prOf(wt, s.branch)
	if p == nil {
		if asked && s.stage == stagePushed {
			s.noPR, _ = strconv.ParseInt(last, 10, 64)
		}
		return s, nil
	}
	switch p.State {
	case "OPEN":
		s.stage, s.pr = stagePR, p.URL
		s.review = map[string]string{"APPROVED": "approved", "CHANGES_REQUESTED": "changes-requested", "REVIEW_REQUIRED": "review-required"}[p.ReviewDecision]
		s.ci = p.ci()
		s.conflict = p.Mergeable == "CONFLICTING"
	case "MERGED":
		// gh matches by branch name: the PR counts only if this work is in it, its head being HEAD or
		// ahead of it; an old PR of a reused name, or a fork's, says nothing about this work. HEAD
		// ahead of the PR, or apart from it, has commits the PR never got.
		if p.HeadRefOid != s.head && !inPR(wt, s.head, p) {
			return s, nil
		}
		s.stage, s.pr = stageBase, p.URL
		if p.MergeCommit != nil && shipped(wt, p.MergeCommit.Oid, prodR) {
			s.stage = stageProd
		}
		// every local commit is in the merged PR (squash merges leave them nowhere else), so
		// nothing is lost
		s.unpushed = 0
	}
	return s, nil
}

var shippedMu sync.Mutex

// .shipped holds "repo commit" per line: heads already proven in prod
func wasShipped(t, repo, head string) bool {
	b, _ := os.ReadFile(path.Join(tasksDir, t, ".shipped"))
	return slices.Contains(strings.Split(string(b), "\n"), repo+" "+head)
}

func markShipped(t, repo, head string) {
	shippedMu.Lock()
	defer shippedMu.Unlock()
	if wasShipped(t, repo, head) {
		return
	}
	if f, err := os.OpenFile(path.Join(tasksDir, t, ".shipped"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", repo, head)
		f.Close()
	}
}

// gap: commits in a clone's base branch that prod doesn't have yet, as last fetched
type gap struct {
	repo, base, prod string
	n                int
	oldest           int64 // unix seconds
}

// gapOf: --cherry-pick counts a promotion by cherry-pick, as shipped() does; --no-merges leaves
// out a merge of prod back into base, which brings nothing to promote
func gapOf(repo string) gap {
	clone := path.Join(root, repo)
	g := gap{repo: repo}
	b, err1 := baseRef(clone, "")
	p, err2 := prodRef(clone, "")
	if err1 != nil || err2 != nil || b == p {
		return g
	}
	g.base, g.prod = strings.TrimPrefix(b, "origin/"), strings.TrimPrefix(p, "origin/")
	out, _ := gitOut(clone, "log", "--format=%ct", "--no-merges", "--cherry-pick", "--right-only", p+"..."+b)
	for _, l := range strings.Fields(out) { // newest first
		g.n++
		g.oldest, _ = strconv.ParseInt(l, 10, 64)
	}
	return g
}

// inPR: is HEAD behind the PR's head, every local commit in the PR? The head may never have
// been fetched (a commit made in GitHub's editor, the branch deleted after the merge), so it is
// fetched from the PR's own ref; when that fails, the answer stays no.
func inPR(wt, head string, p *pr) bool {
	if !gitOK(wt, "cat-file", "-e", p.HeadRefOid+"^{commit}") &&
		(p.Number == 0 || !gitOK(wt, "fetch", "--quiet", "origin", fmt.Sprintf("refs/pull/%d/head", p.Number))) {
		return false
	}
	return isAncestor(wt, head, p.HeadRefOid)
}

// shipped: is the commit in prod, merged or cherry-picked? A squash promoted by cherry-pick lands
// in prod as another commit with the same change, which git cherry marks with "-".
func shipped(dir, commit, prod string) bool {
	if isAncestor(dir, commit, prod) {
		return true
	}
	out, err := gitOut(dir, "cherry", prod, commit, commit+"^")
	if err != nil || out == "" {
		return false
	}
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, "- ") {
			return false
		}
	}
	return true
}

type pr struct {
	Number      int    `json:"number"`
	URL         string `json:"url"`
	State       string `json:"state"`
	MergeCommit *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	HeadRefOid        string `json:"headRefOid"`
	ReviewDecision    string `json:"reviewDecision"`
	Mergeable         string `json:"mergeable"` // MERGEABLE, CONFLICTING, or UNKNOWN while GitHub works it out
	StatusCheckRollup []struct {
		Conclusion string `json:"conclusion"` // check runs
		State      string `json:"state"`      // commit statuses
		Status     string `json:"status"`
	} `json:"statusCheckRollup"`
}

var ciFailed = regexp.MustCompile(`FAILURE|ERROR|TIMED_OUT|CANCELLED|ACTION_REQUIRED|STARTUP_FAILURE`)

// ci: failing if any check failed, running if any hasn't finished, else passing; empty without checks
func (p pr) ci() string {
	if len(p.StatusCheckRollup) == 0 {
		return ""
	}
	running := false
	for _, c := range p.StatusCheckRollup {
		r := c.Conclusion
		if r == "" {
			r = c.State
		}
		if ciFailed.MatchString(r) {
			return "failing"
		}
		running = running || c.Status != "" && c.Status != "COMPLETED" || c.State == "PENDING" || c.State == "EXPECTED"
	}
	if running {
		return "running"
	}
	return "passing"
}

// gh runs the GitHub CLI (IZUMO_GH, else gh) in dir; ok is false without it or when it fails
func gh(dir string, args ...string) (out []byte, ok bool) {
	bin, err := exec.LookPath(cmp.Or(os.Getenv("IZUMO_GH"), "gh"))
	if err != nil {
		return nil, false
	}
	c := exec.Command(bin, args...)
	c.Dir = dir
	out, err = c.Output()
	return out, err == nil
}

// prOf: the latest PR whose head is this branch, nil without gh or a PR; asked: gh answered
func prOf(wt, branch string) (p *pr, asked bool) {
	out, ok := gh(wt, "pr", "list", "--head", branch, "--state", "all", "--limit", "1",
		"--json", "number,url,state,mergeCommit,headRefOid,reviewDecision,mergeable,statusCheckRollup")
	var prs []pr
	if !ok || json.Unmarshal(out, &prs) != nil {
		return nil, false
	}
	if len(prs) == 0 {
		return nil, true
	}
	return &prs[0], true
}
