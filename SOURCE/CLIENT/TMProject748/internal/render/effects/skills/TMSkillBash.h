#pragma once

#include <optional>

#include "TMEffect.h"

// Efeito visual temporario associado a Bash.
// Esta classe nao decide acerto, dano ou alvo; ela somente apresenta o evento
// que ja foi aceito pelo fluxo de jogo.
class TMSkillBash : public TMEffect
{
public:
	TMSkillBash(TMVector3 vecPosition, int nType);
	~TMSkillBash();

	// Avanca a animacao usando o tempo do servidor.
	int FrameMove(unsigned int dwServerTime) override;

private:
	// Creates the impact once, at natural expiry; never during teardown.
	void SpawnImpact();

public:
	unsigned int m_dwStartTime; // Inicio do lifecycle visual.
	unsigned int m_dwLifeTime;  // Duracao total do efeito.
	std::optional<unsigned int> m_lastEmission;
};
