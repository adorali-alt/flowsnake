"""Decide whether a Gosper-type curve exists, as an Euler-trail problem.

Choose one step (start junction -> end junction) per sub-island so that the
chosen steps form a trail from P to Q using each step once. By Euler's theorem
that holds iff every junction is balanced (out = in, except P: out = in + 1,
Q: in = out + 1) and the chosen steps are connected. Balance is encoded as
cardinality constraints; connectivity is enforced lazily with cuts.
Usage: euler_sat.py problem.json out.json [trails]
"""
import json, random, sys
from collections import defaultdict
from pysat.card import CardEnc, EncType
from pysat.formula import IDPool
from pysat.solvers import Cadical153

pr = json.load(open(sys.argv[1]))
out_path = sys.argv[2]
want_trails = int(sys.argv[3]) if len(sys.argv) > 3 else 20
steps, P, Q, npts = pr["Steps"], pr["P"], pr["Q"], pr["Points"]
pool = IDPool()
x = [pool.id(("x", i)) for i in range(len(steps))]
clauses = []
by_digit = defaultdict(list)
for i, s in enumerate(steps):
    by_digit[s["Digit"]].append(x[i])
for lits in by_digit.values():
    clauses += CardEnc.equals(lits=lits, bound=1, vpool=pool, encoding=EncType.seqcounter).clauses
outs, ins = defaultdict(list), defaultdict(list)
for i, s in enumerate(steps):
    if s["From"] != s["To"]:
        outs[s["From"]].append(x[i])
        ins[s["To"]].append(x[i])
unsat_balance = False
for v in range(npts):
    b = (v == P) - (v == Q)
    lits = outs[v] + [-l for l in ins[v]]
    bound = b + len(ins[v])
    if not lits:
        if b != 0:
            unsat_balance = True
        continue
    if bound < 0 or bound > len(lits):
        unsat_balance = True
        continue
    clauses += CardEnc.equals(lits=lits, bound=bound, vpool=pool, encoding=EncType.totalizer).clauses

result = {"status": "UNSAT", "cuts": 0, "trails": []}
if not unsat_balance:
    solver = Cadical153(bootstrap_with=clauses)
    while solver.solve():
        model = set(l for l in solver.get_model() if l > 0)
        chosen = [i for i in range(len(steps)) if x[i] in model]
        parent = list(range(npts))
        def find(a):
            while parent[a] != a:
                parent[a] = parent[parent[a]]
                a = parent[a]
            return a
        for i in chosen:
            parent[find(steps[i]["From"])] = find(steps[i]["To"])
        root = find(P)
        comps = defaultdict(set)
        for i in chosen:
            for v in (steps[i]["From"], steps[i]["To"]):
                comps[find(v)].add(v)
        bad = [c for r, c in comps.items() if r != root]
        if not bad:
            # Euler trail(s) from P (randomized Hierholzer)
            for k in range(want_trails):
                rng = random.Random(k)
                adj = defaultdict(list)
                for i in chosen:
                    adj[steps[i]["From"]].append(i)
                for v in adj:
                    rng.shuffle(adj[v])
                stack, trail = [(P, None)], []
                while stack:
                    v, via = stack[-1]
                    if adj[v]:
                        i = adj[v].pop()
                        stack.append((steps[i]["To"], i))
                    else:
                        stack.pop()
                        if via is not None:
                            trail.append(via)
                trail.reverse()
                result["trails"].append(trail)
            result["status"] = "SAT"
            break
        for S in bad:  # cut: a chosen step inside S needs a step crossing S's boundary
            crossing = [x[i] for i, s in enumerate(steps) if (s["From"] in S) != (s["To"] in S)]
            for i in chosen:
                if steps[i]["From"] in S:
                    solver.add_clause([-x[i]] + crossing)
        result["cuts"] += 1
result["balance_infeasible"] = unsat_balance
json.dump(result, open(out_path, "w"))
print(result["status"], "after", result["cuts"], "connectivity cuts;", len(result["trails"]), "trails")
