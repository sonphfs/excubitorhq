# SPDX-License-Identifier: Apache-2.0
"""Compute the OpenSSF Criticality Score with the exact formula of github.com/ossf/criticality_score.

Formula sources (read on 2026-12-24, branch main):
  - config/scorer/original_pike.yml  (= internal/scorer/default_config.yml, the DEFAULT config of the Go v2 tool)
  - internal/scorer/algorithm/wam/wam.go      : score = sum(w_i * v_i) / sum(w_i)
  - internal/scorer/algorithm/input.go        : v_i = f(clamp(x)) / f(T) ; smaller_is_better => x := T - x
  - internal/scorer/algorithm/distribution.go : zipfian f(x) = ln(1 + x)
  - Legacy Python tool (tag v1.0.8, criticality_score/run.py): updated_since weight = -1, total weight 8.5

Three variants are computed:
  go_full   : Go v2 formula with all 10 signals (the value "on paper").
  go_tool   : Go v2 formula with the 3 issue signals set to 0. This is the value the tool and the published
              data return today, because the GitHub issue list API moved to cursor pagination (no more
              rel="last"), so the collector's LastPage count returns 0 (INFERRED from the source code and
              the observed headers, consistent with the data published on 2025-07-25; the binary has NOT
              been run directly).
  py_legacy : legacy Python formula (updated_since weight -1, total weight 8.5).

Run: python3 criticality.py
"""
import math

# (field name, weight, threshold T, smaller_is_better)
PARAMS = [
    ("created_since",           1.0, 120,    False),
    ("updated_since",           1.0, 120,    True),
    ("contributor_count",       2.0, 5000,   False),
    ("org_count",               1.0, 10,     False),
    ("commit_frequency",        1.0, 1000,   False),
    ("recent_release_count",    0.5, 26,     False),
    ("updated_issues_count",    0.5, 5000,   False),
    ("closed_issues_count",     0.5, 5000,   False),
    ("issue_comment_frequency", 1.0, 15,     False),
    ("github_mention_count",    2.0, 500000, False),
]
ISSUE_FIELDS = ("updated_issues_count", "closed_issues_count", "issue_comment_frequency")
TOTAL_W_GO = sum(p[1] for p in PARAMS)          # 10.5
TOTAL_W_PY = TOTAL_W_GO - 2.0                   # 8.5 (updated_since = -1)


def norm(x, T):
    x = max(0.0, min(float(x), T))
    return math.log(1 + x) / math.log(1 + T)


def contributions(sig):
    """Contribution of each signal to the numerator (before dividing by the total weight), Go v2 formula."""
    out = {}
    for name, w, T, inv in PARAMS:
        x = max(0.0, min(float(sig.get(name, 0)), T))
        if inv:
            x = T - x
        out[name] = w * math.log(1 + x) / math.log(1 + T)
    return out


def score_go(sig):
    return sum(contributions(sig).values()) / TOTAL_W_GO


def score_go_tool(sig):
    s = dict(sig)
    for f in ISSUE_FIELDS:
        s[f] = 0
    return score_go(s)


def score_py(sig):
    tot = 0.0
    for name, w, T, inv in PARAMS:
        x = float(sig.get(name, 0))
        v = math.log(1 + x) / math.log(1 + max(x, T))
        tot += (-1.0 if inv else w) * v
    return max(0.0, min(1.0, tot / TOTAL_W_PY))


def S(created, updated, contrib, org, cf, rel, upd_i, clo_i, com, ment):
    return dict(created_since=created, updated_since=updated, contributor_count=contrib, org_count=org,
                commit_frequency=cf, recent_release_count=rel, updated_issues_count=upd_i,
                closed_issues_count=clo_i, issue_comment_frequency=com, github_mention_count=ment)


def row(label, sig):
    return (f"{label:<34} {sig['created_since']:>3} {sig['updated_since']:>3} {sig['contributor_count']:>5} "
            f"{sig['org_count']:>3} {sig['commit_frequency']:>7.2f} {sig['recent_release_count']:>4} "
            f"{sig['updated_issues_count']:>6} {sig['closed_issues_count']:>6} {sig['issue_comment_frequency']:>5.1f} "
            f"{sig['github_mention_count']:>6} | {score_go(sig):.4f}  {score_go_tool(sig):.4f}  {score_py(sig):.4f}")


HDR = (f"{'scenario':<34} {'age':>3} {'upd':>3} {'ctrb':>5} {'org':>3} {'cmt/wk':>7} {'rel':>4} "
       f"{'iss_u':>6} {'iss_c':>6} {'cmnt':>5} {'ment':>6} | go_full  go_tool  py_legacy")


def section(t):
    print("\n" + "=" * 118 + "\n" + t + "\n" + "=" * 118)


# rate = commits per week while active; commit_frequency = commits in the last 365 days / 52
# rel_py = releases per year once steady; recent_release_count = releases in the last 365 days
PROFILES = {
    # level: {month: (contributors, orgs, commit_rate/wk, releases/year, iss_updated_90d, iss_closed_90d, comment_freq, mentions)}
    "low (1 engineer, very small community)": {
        6: (3, 1, 6, 6, 20, 15, 1.0, 1), 12: (5, 1, 5, 6, 30, 22, 1.0, 3),
        24: (8, 2, 4, 6, 40, 30, 1.0, 8), 36: (12, 2, 3, 6, 50, 38, 1.0, 15)},
    "medium (1 engineer + steady community)": {
        6: (10, 2, 12, 14, 80, 60, 2.0, 5), 12: (25, 4, 12, 14, 150, 120, 2.0, 20),
        24: (50, 5, 10, 14, 250, 200, 2.5, 80), 36: (80, 6, 10, 14, 350, 280, 2.5, 200)},
    "high (2-3 maintainers, strong community)": {
        6: (25, 4, 25, 26, 250, 200, 3.0, 20), 12: (60, 6, 25, 26, 500, 420, 3.0, 100),
        24: (130, 8, 20, 26, 900, 750, 3.0, 500), 36: (220, 9, 20, 26, 1200, 1000, 3.0, 1500)},
}


def min_contrib(m, org, ment, fn):
    cf = round(12 * min(52, m * 52 / 12) / 52, 2)
    rel = min(26, round(26 * min(1.0, m / 12)))
    for c in range(1, 5001):
        if fn(S(m, 0, c, org, cf, rel, 150, 120, 2.0, ment)) >= 0.4:
            return c
    return None


def interp(pts, m):
    ks = sorted(pts)
    base = (1, 1, pts[ks[0]][2], pts[ks[0]][3], 0, 0, 0.0, 0)  # month 0
    xs = [0] + ks
    vals = [base] + [pts[k] for k in ks]
    if m >= ks[-1]:
        return pts[ks[-1]]
    for i in range(len(xs) - 1):
        if xs[i] <= m <= xs[i + 1]:
            t = (m - xs[i]) / (xs[i + 1] - xs[i])
            return tuple(vals[i][j] + t * (vals[i + 1][j] - vals[i][j]) for j in range(8))


def main():
    # -----------------------------------------------------------------------------------------------------
    section("0. VALIDATION of the formula against published data (data/20250725_all.csv.gz, column default_score)")
    checks = [
        ("target/goalert",       S(75, 0, 73, 5, 3.65, 1, 0, 0, 0, 1584),      0.48681),
        ("OneUptime/oneuptime",  S(72, 0, 124, 6, 58.69, 227, 0, 0, 0, 341),   0.55439),
        ("keephq/keep",          S(30, 0, 133, 4, 29.29, 266, 0, 0, 0, 13),    0.46983),
        ("grafana/oncall",       S(38, 0, 141, 4, 11.63, 81, 0, 0, 0, 4264),   0.54664),
        ("Netflix/dispatch",     S(66, 0, 84, 3, 18.25, 2, 0, 0, 0, 1780),     0.49844),
        ("prometheus/alertmanager", S(146, 0, 383, 7, 5.25, 3, 0, 0, 0, 9949), 0.58505),
        ("linkedin/oncall",      S(100, 3, 46, 1, 0.08, 5, 0, 0, 0, 16),       0.36810),
    ]
    ok = True
    for name, sig, pub in checks:
        mine = score_go(sig)
        good = abs(mine - pub) < 6e-6
        ok &= good
        print(f"  {name:<26} published={pub:.5f}  script(go)={mine:.5f}  {'MATCH' if good else 'DIFF'}   (py_legacy={score_py(sig):.5f})")
    k8s = S(87, 0, 3999, 5, 97.2, 70, 5395, 3062, 5.5, 454393)
    print(f"  kubernetes (example in the README: 0.99107)  script(go)={score_go(k8s):.5f}  py_legacy={score_py(k8s):.5f}")
    print("  => The Go v2 formula reproduces the published scores:", "YES" if ok else "NO")

    # -----------------------------------------------------------------------------------------------------
    section("1a. Brand-new repository (first day: 1 person, a few commits, no release, no issue)")
    print(HDR)
    new_repo = S(0, 0, 1, 0, 0.1, 0, 0, 0, 0, 0)
    print(row("brand new (profile 'company' empty)", new_repo))
    print(row("brand new ('company' filled in)", S(0, 0, 1, 1, 0.1, 0, 0, 0, 0, 0)))
    print("  Contribution of each signal (numerator; divide by 10.5 for the score):")
    for k, v in contributions(new_repo).items():
        print(f"    {k:<26} {v:.4f}")

    # -----------------------------------------------------------------------------------------------------
    section("1b. Scenarios at 6/12/24/36 months x 3 activity levels (values are our own assumptions, printed in full)")
    print(HDR)
    scen_results = {}
    for lvl, pts in PROFILES.items():
        for m, (ct, og, rate, rpy, iu, ic, cmf, mt) in pts.items():
            weeks_active = min(52, m * 52 / 12)
            cf = round(rate * weeks_active / 52, 2)
            rel = round(rpy * min(1.0, m / 12))
            sig = S(m, 0, ct, og, cf, rel, iu, ic, cmf, mt)
            scen_results[(lvl, m)] = (score_go(sig), score_go_tool(sig), score_py(sig))
            print(row(f"{m:>2}mo {lvl[:28]}", sig))
        print()

    # -----------------------------------------------------------------------------------------------------
    section("1c. MINIMUM combination to reach 0.4")
    print("Theoretical ceiling using only the signals the project owner controls (1 person, org=1, mention=0),")
    print("1000 commits/week, 26 releases, issues at the maximum - to show why it CANNOT be reached alone:")
    for m in (6, 12, 24, 36, 120):
        solo_real = S(m, 0, 1, 1, 15 * min(1, m / 12), min(26, round(26 * min(1, m / 12))), 150, 130, 2.0, 0)
        solo_max = S(m, 0, 1, 1, 1000, 26, 5000, 5000, 15, 0)
        print(f"  {m:>3} months: solo realistic (15 commits/week, 26 releases) go_full={score_go(solo_real):.4f} go_tool={score_go_tool(solo_real):.4f}"
              f" | solo unrealistic maximum go_full={score_go(solo_max):.4f} go_tool={score_go_tool(solo_max):.4f}")

    print("\nMINIMUM number of contributors needed to reach 0.4, when the project owner keeps the controllable signals steady:")
    print("  fixed: updated_since=0; 12 commits/week while active; a release every 2 weeks (26 a year); issues+PRs updated 150 per 90 days,")
    print("  closed 120 per 90 days, 2 comments/issue. Variables out of the owner's control: org count (company of the top 15 contributors), mentions.")
    print(f"  {'month':>5} {'org':>3} {'mention':>7} | {'contributors needed (go_tool: issue=0)':>36} | {'contributors needed (go_full)':>26}")

    for m in (3, 6, 9, 12, 18, 24, 36):
        for org, ment in ((2, 5), (3, 20), (5, 50), (5, 200)):
            a = min_contrib(m, org, ment, score_go_tool)
            b = min_contrib(m, org, ment, score_go)
            print(f"  {m:>5} {org:>3} {ment:>7} | {str(a) if a else '>5000':>36} | {str(b) if b else '>5000':>26}")

    print("\nMonth-by-month trajectory (linear interpolation between the points of the 3 profiles in section 1b) -> first month that reaches 0.4:")

    for lvl, pts in PROFILES.items():
        first = {"go_full": None, "go_tool": None, "py_legacy": None}
        for m in range(1, 61):
            ct, og, rate, rpy, iu, ic, cmf, mt = interp(pts, m)
            sig = S(m, 0, int(ct), int(og), round(rate * min(52, m * 52 / 12) / 52, 2), round(rpy * min(1.0, m / 12)),
                    int(iu), int(ic), round(cmf, 1), int(mt))
            for k, fn in (("go_full", score_go), ("go_tool", score_go_tool), ("py_legacy", score_py)):
                if first[k] is None and fn(sig) >= 0.4:
                    first[k] = m
        f = lambda v: f"month {v}" if v else "not reached within 60 months"
        print(f"  {lvl:<40} go_full: {f(first['go_full']):<30} go_tool: {f(first['go_tool']):<30} py_legacy: {f(first['py_legacy'])}")

    print("\nRealistic minimum combinations proposed (plan targets), scores recomputed:")
    print(HDR)
    targets = [
        ("T+6  minimum (go_tool)",  S(6, 0, 30, 5, 6.0, 13, 150, 120, 2.0, 60)),
        ("T+9  minimum (go_tool)",  S(9, 0, 22, 4, 9.0, 20, 150, 120, 2.0, 35)),
        ("T+12 minimum (go_tool)",  S(12, 0, 20, 4, 12.0, 26, 150, 120, 2.0, 25)),
        ("T+12 proposed (with safety margin)", S(12, 0, 30, 4, 12.0, 26, 150, 120, 2.0, 40)),
        ("T+18 minimum (go_tool)",  S(18, 0, 18, 3, 10.0, 26, 150, 120, 2.0, 25)),
        ("T+24 minimum (go_tool)",  S(24, 0, 15, 3, 10.0, 26, 150, 120, 2.0, 20)),
    ]
    for lab, sig in targets:
        print(row(lab, sig))

    print("\nSensitivity: how much is lost when commits stop (profile 'T+12 proposed'):")
    base = dict(targets[3][1])
    for u in (0, 1, 3, 6, 12):
        s = dict(base, updated_since=u)
        print(f"  updated_since={u:>2} months -> go_full={score_go(s):.4f} go_tool={score_go_tool(s):.4f}")
    print("  (smaller_is_better is inverted before the log, so the penalty is very small: 12 silent months cost only ~0.002;")
    print("   the real loss comes from commit_frequency and recent_release_count dropping to 0 after 365 days.)")
    s = dict(base, updated_since=12, commit_frequency=0, recent_release_count=0, updated_issues_count=10, closed_issues_count=2, issue_comment_frequency=0.5)
    print(f"  abandoned for 12 months (commit=0, release=0) -> go_full={score_go(s):.4f} go_tool={score_go_tool(s):.4f}")

    print("\nMarginal value of each signal (score gained when reaching level X, Go formula, already divided by 10.5):")
    for name, w, T, inv in PARAMS:
        if inv:
            continue
        pts = {"created_since": (6, 12, 24, 36), "contributor_count": (5, 20, 50, 100), "org_count": (1, 3, 5, 10),
               "commit_frequency": (3, 10, 20, 50), "recent_release_count": (6, 12, 26, 26), "updated_issues_count": (30, 150, 500, 1500),
               "closed_issues_count": (30, 150, 500, 1500), "issue_comment_frequency": (1, 2, 4, 8),
               "github_mention_count": (5, 20, 100, 1000)}[name]
        print(f"  {name:<26} " + "  ".join(f"{p}: +{w * norm(p, T) / TOTAL_W_GO:.3f}" for p in pts))

    # -----------------------------------------------------------------------------------------------------
    section("3. Comparison with similar projects - public GitHub data collected on 2026-12-23 (ESTIMATED by this script)")
    print("created_since: taken from the first commit, as the collector does (goalert 2019-05, oneuptime 2019-08, keep 2023-02).")
    print("issues in 90 days: counted with the Search API (updated:>=), NOT the way the tool counts => use only for the go_full column.")
    print(HDR)
    live = [
        ("target/goalert (2026-12-23)",      S(92, 0, 84, 7, 1.44, 1, 112, 55, round(44 / 112, 2), 1988)),
        ("OneUptime/oneuptime (2026-12-23)", S(90, 0, 176, 5, 934.62, 100, 13272, 12559, round(13431 / 13272, 2), 2404)),
        ("keephq/keep (2026-12-23)",         S(47, 0, 216, 7, 3.23, 13, 278, 124, round(399 / 278, 2), 84)),
    ]
    for lab, sig in live:
        print(row(lab, sig))
    print("Scores published on 2025-07-25 (go, issue=0): goalert 0.48681 | oneuptime 0.55439 | keep 0.46983")


if __name__ == "__main__":
    main()
