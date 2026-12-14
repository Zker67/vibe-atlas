package main

import (
	"github.com/egoist/mygo"

	"github.com/Zker67/vibe-atlas/internal/cli"
)

// CLISetup checks the bundled command and the user's Agent Skills.
func (a *Atlas) CLISetup() (cli.Setup, error) {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return cli.Setup{}, err
	}
	return cli.Inspect(resources)
}

// SetCLIIntegration changes just the chosen user's PATH entry or Skill.
// It is a settings action, never a tool exposed to agents.
func (a *Atlas) SetCLIIntegration(target string, install bool) (cli.Setup, error) {
	resources, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return cli.Setup{}, err
	}
	if err := cli.Change(resources, target, install); err != nil {
		return cli.Setup{}, err
	}
	return cli.Inspect(resources)
}

// CLISkill gives the entry Skill to copy for another agent.
func (a *Atlas) CLISkill() string { return cli.Entry() }
