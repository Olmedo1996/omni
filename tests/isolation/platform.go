package isolation

func platformModule() Module {
	return Module{
		Name: "platform",
		Operations: []Operation{
			{ID: "getHealthz", Class: Public, CompanyRef: NoCompanyRef},
			{ID: "getReadyz", Class: Public, CompanyRef: NoCompanyRef},
		},
	}
}
