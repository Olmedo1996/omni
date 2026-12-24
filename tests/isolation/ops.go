package isolation

// opsModule registers the jobs of spec 0047 (operator checks). They read only tables and
// statistics of the whole installation and email the operator, never a company: global.
func opsModule() Module {
	return Module{
		Name: "ops",
		Jobs: []Job{
			{Kind: "ops.check", Class: SystemJob},
			{Kind: "ops.send_alert", Class: SystemJob},
		},
	}
}
