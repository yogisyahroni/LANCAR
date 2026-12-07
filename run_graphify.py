import os
import subprocess

os.chdir(r"E:\antigraviti google\SUDAH DEPLOY\LANCAR")
print("CWD:", os.getcwd())
print("OPENAI_BASE_URL:", os.environ.get("OPENAI_BASE_URL"))
print("GRAPHIFY_MODEL:", os.environ.get("GRAPHIFY_MODEL"))

# Run graphify update .
print("Running graphify update .")
res1 = subprocess.run(["graphify", "update", "."], capture_output=True, text=True)
print("STDOUT:", res1.stdout)
print("STDERR:", res1.stderr)

# Run graphify label --missing-only
print("Running graphify label --missing-only")
res2 = subprocess.run(["graphify", "label", "--missing-only"], capture_output=True, text=True)
print("STDOUT:", res2.stdout)
print("STDERR:", res2.stderr)

# Check graph.json count
import json
with open("graphify-out/graph.json", "r") as f:
    g = json.load(f)
print("Nodes count:", len(g.get("nodes", [])))
print("Edges count:", len(g.get("edges", [])))
