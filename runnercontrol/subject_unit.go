package runnercontrol

import "github.com/deliri/primitive/v2027/runprotocol"

const subjectUnitPrefix = "primitive-run-"

func subjectUnitName(experiment runprotocol.ExperimentID) string {
	return subjectUnitPrefix + experiment.String()
}
