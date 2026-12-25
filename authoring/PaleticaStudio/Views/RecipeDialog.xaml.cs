using System.Windows;
using System.Windows.Controls;
using PaleticaStudio.Core;
namespace PaleticaStudio.Views;

public partial class RecipeDialog : Window
{
    sealed record Choice(Recipe Recipe,double Error)
    {
        public string Hex=>Recipe.Hex;
        public string Summary=>Recipe.Summary;
        public string Origin=>Recipe.Source==PaintMixer.Source?"Расчётная смесь · проверенная формула Paletica":$"{Recipe.Source}, строка {Recipe.Row}";
        public string Difference=>$"ΔE {Error:F2}";
    }
    readonly List<Recipe> available;
    bool ready;
    public Recipe? Selected { get; private set; }
    public string DesiredHex { get; private set; }="";
    public RecipeDialog(RecipeCatalog catalog,int number,string desired)
    {
        InitializeComponent();available=catalog.Eligible(number);ready=true;DesiredBox.Text=desired;RefreshChoices();
    }
    void Desired_Changed(object sender,TextChangedEventArgs e){if(ready)RefreshChoices();}
    void RefreshChoices()
    {
        try
        {
            var wanted=ColourScience.Normalise(DesiredBox.Text);var lab=ColourScience.ToLab(wanted);DesiredHex=wanted;DesiredSwatch.Background=(System.Windows.Media.SolidColorBrush)new System.Windows.Media.BrushConverter().ConvertFromString(wanted)!;
            var ranked=available.Select(r=>new Choice(r,ColourScience.DeltaE(lab,r.Lab))).OrderBy(c=>c.Error).ThenBy(c=>c.Recipe.Portions.Sum()).Take(40).ToList();
            var seeds=ranked.GroupBy(c=>string.Join("|",c.Recipe.Pigments.Order())).Take(6).Select(g=>g.First().Recipe).ToArray();
            var refined=PaintMixer.Refine(lab,seeds,CancellationToken.None);
            var choices=ranked.Concat(refined.Select(r=>new Choice(r,ColourScience.DeltaE(lab,r.Lab)))).DistinctBy(c=>c.Hex).OrderBy(c=>c.Error).ThenBy(c=>c.Recipe.Portions.Sum()).Take(40).ToList();
            Choices.ItemsSource=choices;Choices.SelectedIndex=0;
            MatchInfo.Text=choices.Count==0?"Не найдены подходящие смеси.":choices[0].Error<.001?"Точное совпадение смеси.":$"Ближайшая смесь: {choices[0].Hex}\nОтличие ΔE {choices[0].Error:F2}";
        }
        catch(FormatException){DesiredSwatch.Background=System.Windows.Media.Brushes.Transparent;MatchInfo.Text="Введите 6 цифр HEX, например #87C0C8.";ApplyButton.IsEnabled=false;}
    }
    void Choice_Changed(object sender,SelectionChangedEventArgs e){ApplyButton.IsEnabled=Choices.SelectedItem is Choice;}
    void Picker_Click(object sender,RoutedEventArgs e)
    {
        using var picker=new System.Windows.Forms.ColorDialog{FullOpen=true,AnyColor=true};
        try{picker.Color=System.Drawing.ColorTranslator.FromHtml(ColourScience.Normalise(DesiredBox.Text));}catch{}
        if(picker.ShowDialog()==System.Windows.Forms.DialogResult.OK)DesiredBox.Text=$"#{picker.Color.R:X2}{picker.Color.G:X2}{picker.Color.B:X2}";
    }
    void Apply_Click(object sender,RoutedEventArgs e)
    {
        try{DesiredHex=ColourScience.Normalise(DesiredBox.Text);}catch(FormatException){return;}
        if(Choices.SelectedItem is Choice choice){Selected=choice.Recipe;DialogResult=true;}
    }
}
