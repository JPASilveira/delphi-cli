object FExemplo: TFExemplo
  Left = 200
  Top = 120
  Width = 640
  Height = 480
  Caption = 'Cadastro de Opera'#231#227'o'
  OldCreateOrder = False
  PixelsPerInch = 96
  TextHeight = 13
  object LblStatus: TLabel
    Left = 16
    Top = 16
    Width = 120
    Height = 13
    Caption = 'Situa'#231#227'o Atual'
    Hint = 'Impress'#245'es e Emiss'#227'o'
  end
  object BtnConfirmar: TButton
    Left = 16
    Top = 48
    Width = 100
    Height = 25
    Caption = 'F7 - Consulta Itens'
    TabOrder = 0
    OnClick = BtnConfirmarClick
  end
end
