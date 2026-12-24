package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// The ntfy application shows these texts on the phone of the operator. A topic
// at ntfy.sh is open to everyone who knows its name, so a text gives no detail.

const (
	alertLanguageEnv = "WYD_ALERT_LANGUAGE"
	ntfyHost         = "ntfy.sh"
)

type alertText struct {
	priority int       // ntfy: 1 is silent, 3 is normal and 5 rings
	title    [2]string // English, Portuguese
	action   [2]string
}

var alertTexts = map[string]alertText{
	"server_started": {2, [2]string{"channel started", "canal iniciado"},
		[2]string{"If you did not plan this, the channel fell and came back. Read the log.", "Se você não reiniciou, o canal caiu e voltou. Veja o log."}},
	"economy_difference": {5, [2]string{"possible duplication", "possível duplicação"},
		[2]string{"Items, gold or Donate do not agree with the history. Read the ECONOMY difference lines and freeze the account.", "Itens, gold ou Donate não batem com o histórico. Veja as linhas ECONOMY difference e congele a conta."}},
	"economy_growth": {4, [2]string{"unusual gain", "ganho fora do normal"},
		[2]string{"An account gained items or gold without a valid reason. Read the ECONOMY growth lines.", "Uma conta ganhou itens ou gold sem motivo válido. Veja as linhas ECONOMY growth."}},
	"economy_audit_failed": {3, [2]string{"economy audit stopped", "conferência da economia parou"},
		[2]string{"The audit did not finish. Read the cause in the log.", "A conferência não terminou. Veja a causa no log."}},
	"economy_cut_stopped": {3, [2]string{"history no longer shrinks", "histórico parou de ser limpo"},
		[2]string{"A difference or a failure stopped the history cut. Read the ECONOMY history lines.", "Uma diferença ou uma falha parou a limpeza do histórico. Veja as linhas ECONOMY history."}},
	"wrong_setting": {4, [2]string{"wrong setting", "configuração errada"},
		[2]string{"The server ignores a wrong economy setting. Read the ERROR lines of the start.", "O servidor ignorou uma configuração errada da economia. Veja as linhas ERROR do início."}},
	"economy_history_large": {3, [2]string{"history is too large", "histórico grande demais"},
		[2]string{"The item and gold history is larger than expected. Check the disk and the history cut.", "O histórico de itens e gold passou do tamanho esperado. Confira o disco e a limpeza."}},
	"disk_low": {5, [2]string{"disk almost full", "disco quase cheio"},
		[2]string{"A full disk stops the database. Free space on the server now.", "Disco cheio para o banco de dados. Libere espaço no servidor agora."}},
	"persistence_quarantine": {5, [2]string{"account locked for safety", "conta travada por segurança"},
		[2]string{"The database did not confirm a write. Do not restart before you read the procedure.", "O banco não confirmou uma gravação. Não reinicie antes de ler o procedimento."}},
	"economy_write_rejected": {4, [2]string{"contradictory write refused", "gravação contraditória recusada"},
		[2]string{"The player kept the previous state. Look for a repeated item in the log.", "O jogador ficou com o estado anterior. Procure um item repetido no log."}},
	"database_write_failed": {4, [2]string{"a save failed", "uma gravação falhou"},
		[2]string{"The server tries again. Check the database and its disk.", "O servidor vai tentar de novo. Confira o banco e o disco."}},
	"rejected_actions": {3, [2]string{"suspicious client", "cliente suspeito"},
		[2]string{"A player sent many invalid actions and was disconnected. Read the SECURITY lines.", "Um jogador enviou muitas ações inválidas e foi desconectado. Veja as linhas SECURITY."}},
	"database_unavailable": {5, [2]string{"database does not answer", "banco de dados não responde"},
		[2]string{"Check the database service and its disk now.", "Confira agora o serviço do banco e o disco."}},
}

// ntfyTopic returns the root address and the topic of an ntfy.sh address.
func ntfyTopic(target *url.URL) (root, topic string, ok bool) {
	topic = strings.Trim(target.Path, "/")
	if !strings.EqualFold(target.Host, ntfyHost) || topic == "" || strings.Contains(topic, "/") {
		return "", "", false
	}
	return "https://" + ntfyHost + "/", topic, true
}

func ntfyBody(topic string, message alertMessage, portuguese bool) []byte {
	language := 0
	count := "New: %d. Open: %d."
	if portuguese {
		language, count = 1, "Novos: %d. Em aberto: %d."
	}
	text, known := alertTexts[message.Alert]
	if !known {
		text = alertText{priority: 3, title: [2]string{message.Alert, message.Alert}, action: [2]string{message.Text, message.Text}}
	}
	body, _ := json.Marshal(struct {
		Topic    string `json:"topic"`
		Title    string `json:"title"`
		Message  string `json:"message"`
		Priority int    `json:"priority"`
	}{topic, fmt.Sprintf("WYD CH%d: %s", message.Channel, text.title[language]),
		text.action[language] + "\n" + fmt.Sprintf(count, message.New, message.Total) + "\n" + message.Alert, text.priority})
	return body
}
