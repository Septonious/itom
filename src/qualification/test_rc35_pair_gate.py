import copy
import unittest

from rc35_pair_gate import compare

def fixture(controller):
    def phase(name):
        return {"name":name,"success":True,"application_rtt":{"median_ms":60,"p95_ms":100},
                "download":{"full_phase_mbps":220},"upload":{"full_phase_mbps":220}}
    runs=[]
    for i in range(3):
        for duplex in (False,True):
            runs.append({"name":f"{i}-{duplex}","complete":True,"minimum_screen":True,"ideal_screen":True,
                         "profile":"rc35-low-rtt","extra_append_service_ms":0,"append_tag_delay_ms":0,
                         "duration_s":20,"duplex":duplex,"dns_mode":"off","dns_propagation_rtt_ms":6,
                         "phases":[phase("duplex")] if duplex else [phase("download"),phase("upload")]})
    return {"source_sha":"a","fixture_patch_sha256":"b","go":"go1.27.1","account_ceiling":8,
            "bulk_profile":"bulk512","append_tag_delay_ms":0,"dns":"off","dns_propagation_rtt_ms":6,
            "controller":controller,"runs":runs}

class PairGateTest(unittest.TestCase):
    def setUp(self):
        self.b,self.c=fixture("baseline"),fixture("candidate")
    def test_matched(self):
        self.assertTrue(compare(self.b,self.c)["pass"])
        self.assertFalse(compare(self.b,self.c)["qualification"])
    def test_each_repetition(self):
        self.c["runs"][0]["minimum_screen"]=False
        self.assertFalse(compare(self.b,self.c)["pass"])
    def test_missing_and_duplicate(self):
        self.c["runs"].pop()
        self.assertFalse(compare(self.b,self.c)["pass"])
        self.c["runs"].append(copy.deepcopy(self.c["runs"][0]))
        self.assertFalse(compare(self.b,self.c)["pass"])
    def test_provenance(self):
        self.c["account_ceiling"]=0
        self.assertFalse(compare(self.b,self.c)["pass"])
    def test_no_tradeoff(self):
        for run in self.c["runs"]:
            for phase in run["phases"]:
                phase["application_rtt"]["p95_ms"]=150
        self.assertIn("duplex p95_ms: material regression",compare(self.b,self.c)["errors"])
    def test_nan_rejected(self):
        self.c["runs"][0]["phases"][0]["download"]["full_phase_mbps"]=float("nan")
        self.assertFalse(compare(self.b,self.c)["pass"])
    def test_ideal_target(self):
        self.c["runs"][0]["ideal_screen"]=False
        self.assertFalse(compare(self.b,self.c)["pass"])

if __name__=="__main__":
    unittest.main()
