package domain

import (
	"errors"
	"fmt"
	"slices"
)

var ErrUnknownCatalogValue = errors.New("unknown catalog value")

type UnknownCatalogValueError struct {
	Catalog string
	Value   string
}

func (e *UnknownCatalogValueError) Error() string {
	return fmt.Sprintf("%s %q: %s", e.Catalog, e.Value, ErrUnknownCatalogValue)
}

func (e *UnknownCatalogValueError) Unwrap() error { return ErrUnknownCatalogValue }

type Area string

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
	AreaData             Area = "data"
	AreaAI               Area = "ai"
	AreaDBA              Area = "dba"
)

type Level string

const (
	LevelIntern     Level = "intern"
	LevelTrainee    Level = "trainee"
	LevelJunior     Level = "junior"
	LevelMid        Level = "mid"
	LevelSenior     Level = "senior"
	LevelSpecialist Level = "specialist"
)

type ContractType string

const (
	ContractEmployee   ContractType = "employee"
	ContractContractor ContractType = "contractor"
	ContractInternship ContractType = "internship"
)

type Region string

const RegionLatam Region = "latam"

func (r Region) OpenToBrazil() bool { return r == RegionLatam }

func (r Region) Countries() []Country {
	if r != RegionLatam {
		return nil
	}
	codes := []string{
		"AR", "BO", "BR", "CL", "CO", "CR", "CU", "DO", "EC", "SV",
		"GT", "HN", "MX", "NI", "PA", "PY", "PE", "UY", "VE",
	}
	out := make([]Country, len(codes))
	for i, code := range codes {
		out[i] = Country{code: code}
	}
	return out
}

type WorkModel string

const (
	WorkModelRemote WorkModel = "remote"
	WorkModelHybrid WorkModel = "hybrid"
	WorkModelOnsite WorkModel = "onsite"
)

func Areas() []Area {
	return []Area{
		AreaBackend, AreaFrontend, AreaFullstack, AreaGamedev, AreaMobile,
		AreaDevops, AreaCloud, AreaInfraSRE, AreaSecurity, AreaQA,
		AreaLowLevel, AreaCryptoWeb3, AreaArchitect, AreaSoftwareEngineer,
		AreaData, AreaAI, AreaDBA,
	}
}

func Levels() []Level {
	return []Level{
		LevelIntern, LevelTrainee, LevelJunior, LevelMid, LevelSenior,
		LevelSpecialist,
	}
}

func ContractTypes() []ContractType {
	return []ContractType{ContractEmployee, ContractContractor, ContractInternship}
}

func Regions() []Region {
	return []Region{RegionLatam}
}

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

func ParseArea(s string) (Area, error) {
	return parseCatalog("area", Areas(), s)
}

func ParseLevel(s string) (Level, error) {
	return parseCatalog("level", Levels(), s)
}

func ParseContractType(s string) (ContractType, error) {
	return parseCatalog("contract type", ContractTypes(), s)
}

func ParseWorkModel(s string) (WorkModel, error) {
	return parseCatalog("work model", WorkModels(), s)
}

func ParseRegion(s string) (Region, error) {
	return parseCatalog("region", Regions(), s)
}
