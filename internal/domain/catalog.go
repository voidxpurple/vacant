package domain

import (
	"errors"
	"fmt"
	"slices"
)

// ErrUnknownCatalogValue is returned when a value is not in its catalog.
var ErrUnknownCatalogValue = errors.New("unknown catalog value")

// UnknownCatalogValueError names the catalog and the value that failed to
// parse. It matches ErrUnknownCatalogValue with errors.Is.
type UnknownCatalogValueError struct {
	Catalog string
	Value   string
}

func (e *UnknownCatalogValueError) Error() string {
	return fmt.Sprintf("%s %q: %s", e.Catalog, e.Value, ErrUnknownCatalogValue)
}

// Unwrap lets errors.Is match ErrUnknownCatalogValue.
func (e *UnknownCatalogValueError) Unwrap() error { return ErrUnknownCatalogValue }

// Area is the field of work of a job (R-002).
type Area string

// The areas of R-002.
const (
	AreaBackend          Area = "backend"
	AreaFrontend         Area = "frontend"
	AreaFullstack        Area = "fullstack"
	AreaGamedev          Area = "gamedev"
	AreaMobile           Area = "mobile"
	AreaDevops           Area = "devops"
	AreaCloud            Area = "cloud"
	AreaInfraSRE         Area = "infra-sre"
	AreaSecurity         Area = "security"
	AreaQA               Area = "qa"
	AreaLowLevel         Area = "low-level"
	AreaCryptoWeb3       Area = "crypto-web3"
	AreaArchitect        Area = "architect"
	AreaSoftwareEngineer Area = "software-engineer"
)

// Level is the seniority of a job (R-002).
type Level string

// The levels of R-002.
const (
	LevelIntern     Level = "intern"
	LevelTrainee    Level = "trainee"
	LevelJunior     Level = "junior"
	LevelMid        Level = "mid"
	LevelSenior     Level = "senior"
	LevelSpecialist Level = "specialist"
)

// ContractType is the hiring contract of a job (R-002).
type ContractType string

// The contract types of R-002.
const (
	ContractCLT ContractType = "CLT"
	ContractPJ  ContractType = "PJ"
)

// WorkModel is where the work happens (R-002).
type WorkModel string

// The work models of R-002.
const (
	WorkModelRemote WorkModel = "remote"
	WorkModelHybrid WorkModel = "hybrid"
	WorkModelOnsite WorkModel = "onsite"
)

// Areas returns the areas in catalog order.
func Areas() []Area {
	return []Area{
		AreaBackend, AreaFrontend, AreaFullstack, AreaGamedev, AreaMobile,
		AreaDevops, AreaCloud, AreaInfraSRE, AreaSecurity, AreaQA,
		AreaLowLevel, AreaCryptoWeb3, AreaArchitect, AreaSoftwareEngineer,
	}
}

// Levels returns the levels in catalog order.
func Levels() []Level {
	return []Level{
		LevelIntern, LevelTrainee, LevelJunior, LevelMid, LevelSenior,
		LevelSpecialist,
	}
}

// ContractTypes returns the contract types in catalog order.
func ContractTypes() []ContractType {
	return []ContractType{ContractCLT, ContractPJ}
}

// WorkModels returns the work models in catalog order.
func WorkModels() []WorkModel {
	return []WorkModel{WorkModelRemote, WorkModelHybrid, WorkModelOnsite}
}

func parseCatalog[T ~string](catalog string, values []T, s string) (T, error) {
	v := T(s)
	if !slices.Contains(values, v) {
		var zero T
		return zero, &UnknownCatalogValueError{Catalog: catalog, Value: s}
	}
	return v, nil
}

// ParseArea returns the Area named exactly s.
func ParseArea(s string) (Area, error) {
	return parseCatalog("area", Areas(), s)
}

// ParseLevel returns the Level named exactly s.
func ParseLevel(s string) (Level, error) {
	return parseCatalog("level", Levels(), s)
}

// ParseContractType returns the ContractType named exactly s.
func ParseContractType(s string) (ContractType, error) {
	return parseCatalog("contract type", ContractTypes(), s)
}

// ParseWorkModel returns the WorkModel named exactly s.
func ParseWorkModel(s string) (WorkModel, error) {
	return parseCatalog("work model", WorkModels(), s)
}
